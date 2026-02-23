package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// roundTripFunc is a helper type for mocking HTTP transports in tests.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestExtractVideoID(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{"watch URL", "https://www.youtube.com/watch?v=dEsZuQekSgw", "dEsZuQekSgw", false},
		{"short URL", "https://youtu.be/dEsZuQekSgw", "dEsZuQekSgw", false},
		{"live URL", "https://www.youtube.com/live/dEsZuQekSgw", "dEsZuQekSgw", false},
		{"with extra params", "https://www.youtube.com/watch?v=dEsZuQekSgw&t=120", "dEsZuQekSgw", false},
		{"bare ID", "dEsZuQekSgw", "dEsZuQekSgw", false},
		{"leading/trailing spaces URL", "  https://www.youtube.com/watch?v=dEsZuQekSgw  ", "dEsZuQekSgw", false},
		{"leading/trailing spaces bare ID", "  dEsZuQekSgw  ", "dEsZuQekSgw", false},
		{"too short", "abc", "", true},
		{"too long", "abcdefghijklm", "", true},
		{"empty", "", "", true},
		{"invalid URL", "https://example.com/video", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := extractVideoID(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("extractVideoID(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("extractVideoID(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestExtractContinuation(t *testing.T) {
	tests := []struct {
		name    string
		html    string
		want    string
		wantErr bool
	}{
		{
			"valid continuation with ytInitialData",
			`<script>var ytInitialData = {"liveChatRenderer":{"foo":"bar","reloadContinuationData":{"continuation":"abc123"}}};</script>`,
			"abc123",
			false,
		},
		{
			"valid continuation without ytInitialData (fallback)",
			`"liveChatRenderer":{"foo":"bar","reloadContinuationData":{"continuation":"abc123"}`,
			"abc123",
			false,
		},
		{
			"no live chat renderer",
			`<script>var ytInitialData = {"videoRenderer":{"foo":"bar"}};</script>`,
			"",
			true,
		},
		{
			"no reload continuation data",
			`<script>var ytInitialData = {"liveChatRenderer":{"foo":"bar"}};</script>`,
			"",
			true,
		},
		{
			"no continuation token in section",
			`<script>var ytInitialData = {"liveChatRenderer":{"reloadContinuationData":{"otherField":"value"}}};</script>`,
			"",
			true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := extractContinuation(tt.html)
			if (err != nil) != tt.wantErr {
				t.Fatalf("extractContinuation() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("extractContinuation() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestExtractYtInitialData(t *testing.T) {
	tests := []struct {
		name    string
		html    string
		wantErr bool
	}{
		{
			"valid ytInitialData",
			`<script>var ytInitialData = {"key":"value"};</script>`,
			false,
		},
		{
			"no ytInitialData",
			`<html><body>no data</body></html>`,
			true,
		},
		{
			"no terminating semicolon",
			`<script>var ytInitialData = {"key":"value"}`,
			true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := extractYtInitialData(tt.html)
			if (err != nil) != tt.wantErr {
				t.Fatalf("extractYtInitialData() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && got == "" {
				t.Error("extractYtInitialData() returned empty string")
			}
		})
	}
}

func TestFetchInitialData(t *testing.T) {
	html := `<html><script>
"INNERTUBE_API_KEY":"test_api_key","clientVersion":"2.999"
</script><script>var ytInitialData = {"liveChatRenderer":{"continuations":[{"reloadContinuationData":{"continuation":"test_token"}}]}};</script></html>`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(html))
	}))
	defer server.Close()

	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme = "http"
		req.URL.Host = server.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(req)
	})
	client := &http.Client{Transport: transport}

	ctx := context.Background()
	data, err := fetchInitialData(ctx, client, "test12345ab")
	if err != nil {
		t.Fatalf("fetchInitialData() error = %v", err)
	}
	if data.APIKey != "test_api_key" {
		t.Errorf("APIKey = %q, want %q", data.APIKey, "test_api_key")
	}
	if data.ClientVersion != "2.999" {
		t.Errorf("ClientVersion = %q, want %q", data.ClientVersion, "2.999")
	}
	if data.Continuation != "test_token" {
		t.Errorf("Continuation = %q, want %q", data.Continuation, "test_token")
	}
}

func TestFetchInitialData_HTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme = "http"
		req.URL.Host = server.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(req)
	})
	client := &http.Client{Transport: transport}

	ctx := context.Background()
	_, err := fetchInitialData(ctx, client, "test12345ab")
	if err == nil {
		t.Fatal("expected error for HTTP 404")
	}
}

func TestExtractPublishDate(t *testing.T) {
	tests := []struct {
		name string
		html string
		want string
	}{
		{
			"RFC3339 format",
			`<meta itemprop="datePublished" content="2024-03-15T00:00:00+09:00">`,
			"2024-03-15",
		},
		{
			"YYYY-MM-DD format",
			`<meta itemprop="datePublished" content="2024-03-15">`,
			"2024-03-15",
		},
		{
			"no datePublished",
			`<html><body>no date</body></html>`,
			"",
		},
		{
			"short content value",
			`<meta itemprop="datePublished" content="abc">`,
			"",
		},
		{
			"long non-RFC3339 string",
			`<meta itemprop="datePublished" content="2024-03-15 12:00:00">`,
			"2024-03-15",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractPublishDate(tt.html)
			if got != tt.want {
				t.Errorf("extractPublishDate() = %q, want %q", got, tt.want)
			}
		})
	}
}
