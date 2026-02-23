package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExtractVideoID(t *testing.T) {
	t.Parallel()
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
			t.Parallel()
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
	t.Parallel()
	tests := []struct {
		name       string
		html       string
		want       string
		wantMethod string
		wantErr    bool
	}{
		{
			"struct parse: realistic YouTube JSON structure",
			`<script>var ytInitialData = {"contents":{"twoColumnWatchNextResults":{"conversationBar":{"liveChatRenderer":{"continuations":[{"reloadContinuationData":{"continuation":"struct_token"}}]}}}}};</script>`,
			"struct_token",
			"struct parse",
			false,
		},
		{
			"recursive parse: liveChatRenderer at unexpected depth",
			`<script>var ytInitialData = {"other":{"nested":{"liveChatRenderer":{"continuations":[{"reloadContinuationData":{"continuation":"recursive_token"}}]}}}};</script>`,
			"recursive_token",
			"recursive search",
			false,
		},
		{
			"string search fallback: liveChatRenderer without valid JSON structure",
			`<script>var ytInitialData = {"liveChatRenderer":{"foo":"bar","reloadContinuationData":{"continuation":"fallback_token"}}};</script>`,
			"fallback_token",
			"string search fallback",
			false,
		},
		{
			"string search fallback: no ytInitialData",
			`"liveChatRenderer":{"foo":"bar","reloadContinuationData":{"continuation":"raw_token"}`,
			"raw_token",
			"string search fallback",
			false,
		},
		{
			"no live chat renderer",
			`<script>var ytInitialData = {"videoRenderer":{"foo":"bar"}};</script>`,
			"",
			"",
			true,
		},
		{
			"liveChatRenderer but no continuations",
			`<script>var ytInitialData = {"contents":{"twoColumnWatchNextResults":{"conversationBar":{"liveChatRenderer":{"header":{}}}}}};</script>`,
			"",
			"",
			true,
		},
		{
			"no continuation token in reloadContinuationData",
			`<script>var ytInitialData = {"liveChatRenderer":{"reloadContinuationData":{"otherField":"value"}}};</script>`,
			"",
			"",
			true,
		},
		{
			"multiple continuations, picks reloadContinuationData",
			`<script>var ytInitialData = {"contents":{"twoColumnWatchNextResults":{"conversationBar":{"liveChatRenderer":{"continuations":[{"invalidatedContinuationData":{"continuation":"wrong"}},{"reloadContinuationData":{"continuation":"correct_token"}}]}}}}};</script>`,
			"correct_token",
			"struct parse",
			false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, method, err := extractContinuation(tt.html)
			if (err != nil) != tt.wantErr {
				t.Fatalf("extractContinuation() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("extractContinuation() token = %q, want %q", got, tt.want)
			}
			if method != tt.wantMethod {
				t.Errorf("extractContinuation() method = %q, want %q", method, tt.wantMethod)
			}
		})
	}
}

func TestExtractYtInitialData(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		html    string
		want    string
		wantErr bool
	}{
		{
			"valid ytInitialData with semicolon",
			`<script>var ytInitialData = {"key":"value"};</script>`,
			`{"key":"value"}`,
			false,
		},
		{
			"valid ytInitialData without semicolon (brace-balanced)",
			`<script>var ytInitialData = {"key":"value"}`,
			`{"key":"value"}`,
			false,
		},
		{
			"no ytInitialData",
			`<html><body>no data</body></html>`,
			"",
			true,
		},
		{
			"unclosed brace",
			`<script>var ytInitialData = {"key":"value"`,
			"",
			true,
		},
		{
			"braces inside strings are ignored",
			`<script>var ytInitialData = {"key":"va{lu}e"};</script>`,
			`{"key":"va{lu}e"}`,
			false,
		},
		{
			"escaped quotes in strings",
			`<script>var ytInitialData = {"key":"val\"ue"};</script>`,
			`{"key":"val\"ue"}`,
			false,
		},
		{
			"nested objects",
			`<script>var ytInitialData = {"a":{"b":{"c":"d"}}};</script>`,
			`{"a":{"b":{"c":"d"}}}`,
			false,
		},
		{
			"does not start with brace",
			`<script>var ytInitialData = "not json";</script>`,
			"",
			true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := extractYtInitialData(tt.html)
			if (err != nil) != tt.wantErr {
				t.Fatalf("extractYtInitialData() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.want != "" && got != tt.want {
				t.Errorf("extractYtInitialData() = %q, want %q", got, tt.want)
			}
			if !tt.wantErr && got == "" {
				t.Error("extractYtInitialData() returned empty string")
			}
		})
	}
}

func TestFetchInitialData(t *testing.T) {
	t.Parallel()
	html := `<html><script>
ytcfg.set({"INNERTUBE_API_KEY":"test_api_key","INNERTUBE_CONTEXT":{"client":{"clientVersion":"2.999"}}});
</script><script>var ytInitialData = {"contents":{"twoColumnWatchNextResults":{"conversationBar":{"liveChatRenderer":{"continuations":[{"reloadContinuationData":{"continuation":"test_token"}}]}}}}};</script></html>`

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
	if data.ContinuationMethod != "struct parse" {
		t.Errorf("ContinuationMethod = %q, want %q", data.ContinuationMethod, "struct parse")
	}
}

func TestFetchInitialData_InvalidVideoID(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		videoID string
	}{
		{"too short", "abc"},
		{"too long", "abcdefghijklm"},
		{"empty", ""},
		{"contains space", "abc def ghij"},
		{"special chars", "abc!@#$%^&()"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := fetchInitialData(context.Background(), nil, tt.videoID)
			if err == nil {
				t.Fatalf("fetchInitialData(%q) expected error, got nil", tt.videoID)
			}
			if !strings.Contains(err.Error(), "invalid video ID") {
				t.Errorf("fetchInitialData(%q) error = %v, want 'invalid video ID'", tt.videoID, err)
			}
		})
	}
}

func TestFetchInitialData_FallbackWithoutYtcfg(t *testing.T) {
	t.Parallel()
	// ytcfg.set がない場合は HTML 全体からフォールバックで抽出する
	html := `<html><script>
"INNERTUBE_API_KEY":"fallback_key","clientVersion":"3.000"
</script><script>var ytInitialData = {"contents":{"twoColumnWatchNextResults":{"conversationBar":{"liveChatRenderer":{"continuations":[{"reloadContinuationData":{"continuation":"fb_token"}}]}}}}};</script></html>`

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
	if data.APIKey != "fallback_key" {
		t.Errorf("APIKey = %q, want %q", data.APIKey, "fallback_key")
	}
	if data.ClientVersion != "3.000" {
		t.Errorf("ClientVersion = %q, want %q", data.ClientVersion, "3.000")
	}
	if data.Continuation != "fb_token" {
		t.Errorf("Continuation = %q, want %q", data.Continuation, "fb_token")
	}
	if data.ContinuationMethod != "struct parse" {
		t.Errorf("ContinuationMethod = %q, want %q", data.ContinuationMethod, "struct parse")
	}
}

func TestFetchInitialData_HTTPError(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
		{
			"invalid long string",
			`<meta itemprop="datePublished" content="not-a-valid-date-string">`,
			"",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := extractPublishDate(tt.html)
			if got != tt.want {
				t.Errorf("extractPublishDate() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFindJSONObjectEnd(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		s    string
		want int
	}{
		{"simple object", `{"a":"b"}rest`, 9},
		{"nested objects", `{"a":{"b":"c"}}rest`, 15},
		{"braces in string", `{"a":"}{"}rest`, 10},
		{"escaped quote in string", `{"a":"val\"ue"}rest`, 15},
		{"empty object", `{}rest`, 2},
		{"unclosed brace", `{"a":"b"`, -1},
		{"empty string", ``, -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := findJSONObjectEnd(tt.s)
			if got != tt.want {
				t.Errorf("findJSONObjectEnd(%q) = %d, want %d", tt.s, got, tt.want)
			}
		})
	}
}

func TestExtractYtcfgBlock(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		html string
		want string
	}{
		{
			"valid ytcfg.set block",
			`<script>ytcfg.set({"INNERTUBE_API_KEY":"key123","clientVersion":"2.1"});</script>`,
			`{"INNERTUBE_API_KEY":"key123","clientVersion":"2.1"}`,
		},
		{
			"no ytcfg.set",
			`<script>var x = 1;</script>`,
			"",
		},
		{
			"ytcfg.set with non-object argument",
			`<script>ytcfg.set("key", "value");</script>`,
			"",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := extractYtcfgBlock(tt.html)
			if got != tt.want {
				t.Errorf("extractYtcfgBlock() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestExtractAPIKeyFromYtcfg(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		html string
		want string
	}{
		{
			"from ytcfg.set block",
			`<script>ytcfg.set({"INNERTUBE_API_KEY":"ytcfg_key","other":"val"});</script>` +
				`<script>"INNERTUBE_API_KEY":"html_key"</script>`,
			"ytcfg_key",
		},
		{
			"fallback to HTML-wide search",
			`<script>"INNERTUBE_API_KEY":"html_key"</script>`,
			"html_key",
		},
		{
			"not found",
			`<html>no key here</html>`,
			"",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := extractAPIKeyFromYtcfg(tt.html)
			if got != tt.want {
				t.Errorf("extractAPIKeyFromYtcfg() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestExtractClientVersionFromYtcfg(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		html string
		want string
	}{
		{
			"from ytcfg.set block",
			`<script>ytcfg.set({"clientVersion":"2.ytcfg","INNERTUBE_API_KEY":"k"});</script>` +
				`<script>"clientVersion":"2.html"</script>`,
			"2.ytcfg",
		},
		{
			"fallback to HTML-wide search",
			`<script>"clientVersion":"2.html"</script>`,
			"2.html",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := extractClientVersionFromYtcfg(tt.html)
			if got != tt.want {
				t.Errorf("extractClientVersionFromYtcfg() = %q, want %q", got, tt.want)
			}
		})
	}
}
