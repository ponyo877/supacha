package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestExtractSuperChats(t *testing.T) {
	// ヘルパー
	strPtr := func(s string) *paidRenderer {
		return &paidRenderer{
			PurchaseAmountText: textRun{SimpleText: s},
			AuthorName:         textRun{SimpleText: "TestUser"},
		}
	}

	resp := &replayResponse{
		ContinuationContents: &continuationContents{
			LiveChatContinuation: &liveChatContinuation{
				Actions: []replayAction{
					{
						ReplayChatItemAction: &replayChatItemAction{
							VideoOffsetTimeMsec: "60000",
							Actions: []innerAction{
								{
									AddChatItemAction: &addChatItemAction{
										Item: chatItem{
											LiveChatPaidMessageRenderer: strPtr("$10.00"),
										},
									},
								},
							},
						},
					},
					{
						ReplayChatItemAction: &replayChatItemAction{
							VideoOffsetTimeMsec: "120000",
							Actions: []innerAction{
								{
									AddChatItemAction: &addChatItemAction{
										Item: chatItem{
											LiveChatPaidStickerRenderer: strPtr("¥500"),
										},
									},
								},
							},
						},
					},
					// 通常チャット(スーパーチャットではない)
					{
						ReplayChatItemAction: &replayChatItemAction{
							VideoOffsetTimeMsec: "180000",
							Actions: []innerAction{
								{
									AddChatItemAction: &addChatItemAction{
										Item: chatItem{}, // paidRenderer == nil
									},
								},
							},
						},
					},
				},
			},
		},
	}

	chats, skipped := extractSuperChats(resp)

	if len(chats) != 2 {
		t.Fatalf("extractSuperChats: got %d chats, want 2", len(chats))
	}
	if skipped != 0 {
		t.Errorf("extractSuperChats: got %d skipped, want 0", skipped)
	}

	// 1件目: $10.00
	if chats[0].Currency != "USD" {
		t.Errorf("chats[0].Currency = %q, want %q", chats[0].Currency, "USD")
	}
	if chats[0].Amount != 10.00 {
		t.Errorf("chats[0].Amount = %f, want 10.00", chats[0].Amount)
	}
	if chats[0].OffsetMsec != 60000 {
		t.Errorf("chats[0].OffsetMsec = %d, want 60000", chats[0].OffsetMsec)
	}

	// 2件目: ¥500
	if chats[1].Currency != "JPY" {
		t.Errorf("chats[1].Currency = %q, want %q", chats[1].Currency, "JPY")
	}
	if chats[1].Amount != 500 {
		t.Errorf("chats[1].Amount = %f, want 500", chats[1].Amount)
	}
}

func TestExtractSuperChats_NilResponse(t *testing.T) {
	resp := &replayResponse{}
	chats, skipped := extractSuperChats(resp)
	if chats != nil {
		t.Errorf("expected nil chats, got %v", chats)
	}
	if skipped != 0 {
		t.Errorf("expected 0 skipped, got %d", skipped)
	}
}

func TestExtractSuperChats_UnparseableAmount(t *testing.T) {
	resp := &replayResponse{
		ContinuationContents: &continuationContents{
			LiveChatContinuation: &liveChatContinuation{
				Actions: []replayAction{
					{
						ReplayChatItemAction: &replayChatItemAction{
							VideoOffsetTimeMsec: "0",
							Actions: []innerAction{
								{
									AddChatItemAction: &addChatItemAction{
										Item: chatItem{
											LiveChatPaidMessageRenderer: &paidRenderer{
												PurchaseAmountText: textRun{SimpleText: "INVALID"},
												AuthorName:         textRun{SimpleText: "User"},
											},
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	chats, skipped := extractSuperChats(resp)
	if len(chats) != 0 {
		t.Errorf("expected 0 chats, got %d", len(chats))
	}
	if skipped != 1 {
		t.Errorf("expected 1 skipped, got %d", skipped)
	}
}

func TestExtractSuperChats_InvalidOffset(t *testing.T) {
	resp := &replayResponse{
		ContinuationContents: &continuationContents{
			LiveChatContinuation: &liveChatContinuation{
				Actions: []replayAction{
					{
						ReplayChatItemAction: &replayChatItemAction{
							VideoOffsetTimeMsec: "not_a_number",
							Actions: []innerAction{
								{
									AddChatItemAction: &addChatItemAction{
										Item: chatItem{
											LiveChatPaidMessageRenderer: &paidRenderer{
												PurchaseAmountText: textRun{SimpleText: "$5.00"},
												AuthorName:         textRun{SimpleText: "User"},
											},
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	chats, skipped := extractSuperChats(resp)
	if len(chats) != 1 {
		t.Fatalf("expected 1 chat, got %d", len(chats))
	}
	if skipped != 0 {
		t.Errorf("expected 0 skipped, got %d", skipped)
	}
	if chats[0].OffsetMsec != 0 {
		t.Errorf("expected OffsetMsec=0 for invalid offset, got %d", chats[0].OffsetMsec)
	}
}

func TestNextContinuation(t *testing.T) {
	tests := []struct {
		name string
		resp *replayResponse
		want string
	}{
		{
			"nil contents",
			&replayResponse{},
			"",
		},
		{
			"with continuation",
			&replayResponse{
				ContinuationContents: &continuationContents{
					LiveChatContinuation: &liveChatContinuation{
						Continuations: []continuationWrapper{
							{LiveChatReplayContinuationData: &continuationData{Continuation: "token123"}},
						},
					},
				},
			},
			"token123",
		},
		{
			"empty continuations",
			&replayResponse{
				ContinuationContents: &continuationContents{
					LiveChatContinuation: &liveChatContinuation{
						Continuations: []continuationWrapper{},
					},
				},
			},
			"",
		},
		{
			"nil continuation data",
			&replayResponse{
				ContinuationContents: &continuationContents{
					LiveChatContinuation: &liveChatContinuation{
						Continuations: []continuationWrapper{
							{LiveChatReplayContinuationData: nil},
						},
					},
				},
			},
			"",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := nextContinuation(tt.resp)
			if got != tt.want {
				t.Errorf("nextContinuation() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCountActions(t *testing.T) {
	tests := []struct {
		name string
		resp *replayResponse
		want int
	}{
		{
			"nil continuation",
			&replayResponse{},
			0,
		},
		{
			"with actions",
			&replayResponse{
				ContinuationContents: &continuationContents{
					LiveChatContinuation: &liveChatContinuation{
						Actions: []replayAction{{}, {}, {}},
					},
				},
			},
			3,
		},
		{
			"empty actions",
			&replayResponse{
				ContinuationContents: &continuationContents{
					LiveChatContinuation: &liveChatContinuation{
						Actions: []replayAction{},
					},
				},
			},
			0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := countActions(tt.resp)
			if got != tt.want {
				t.Errorf("countActions() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestFetchReplayPage(t *testing.T) {
	response := replayResponse{
		ContinuationContents: &continuationContents{
			LiveChatContinuation: &liveChatContinuation{
				Actions: []replayAction{
					{
						ReplayChatItemAction: &replayChatItemAction{
							VideoOffsetTimeMsec: "60000",
							Actions: []innerAction{
								{
									AddChatItemAction: &addChatItemAction{
										Item: chatItem{
											LiveChatPaidMessageRenderer: &paidRenderer{
												PurchaseAmountText: textRun{SimpleText: "$10.00"},
												AuthorName:         textRun{SimpleText: "TestUser"},
											},
										},
									},
								},
							},
						},
					},
				},
				Continuations: []continuationWrapper{
					{LiveChatReplayContinuationData: &continuationData{Continuation: "next_token"}},
				},
			},
		},
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()

	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme = "http"
		req.URL.Host = server.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(req)
	})
	client := &http.Client{Transport: transport}

	ctx := context.Background()
	resp, next, err := fetchReplayPage(ctx, client, "test_key", "2.999", "test_cont", &adaptiveRateLimiter{})
	if err != nil {
		t.Fatalf("fetchReplayPage() error = %v", err)
	}
	if next != "next_token" {
		t.Errorf("next = %q, want %q", next, "next_token")
	}
	lc := resp.liveChatContinuation()
	if lc == nil {
		t.Fatal("liveChatContinuation is nil")
	}
	if len(lc.Actions) != 1 {
		t.Errorf("got %d actions, want 1", len(lc.Actions))
	}
}

func TestFetchReplayPage_HTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme = "http"
		req.URL.Host = server.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(req)
	})
	client := &http.Client{Transport: transport}

	ctx := context.Background()
	_, _, err := fetchReplayPage(ctx, client, "test_key", "2.999", "test_cont", &adaptiveRateLimiter{})
	if err == nil {
		t.Fatal("expected error for HTTP 500")
	}
}

func TestBuildReplayURL(t *testing.T) {
	got, err := buildReplayURL("test&key=injected")
	if err != nil {
		t.Fatalf("buildReplayURL() error = %v", err)
	}
	// key should be URL-encoded
	if got == "" {
		t.Fatal("buildReplayURL() returned empty string")
	}
	// Verify that the special characters are encoded
	if testing.Verbose() {
		t.Logf("URL: %s", got)
	}
	// The URL should not contain an unencoded "&key="
	// net/url.Values.Encode properly escapes & to %26
	if contains := "test%26key%3Dinjected"; !containsSubstring(got, contains) {
		t.Errorf("buildReplayURL() = %q, want URL-encoded key containing %q", got, contains)
	}
}

func containsSubstring(s, sub string) bool {
	return len(s) >= len(sub) && searchSubstring(s, sub)
}

func searchSubstring(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestAdaptiveRateLimiter_OnSuccess(t *testing.T) {
	r := &adaptiveRateLimiter{
		currentDelay: 1 * time.Second,
		baseDelay:    500 * time.Millisecond,
		maxDelay:     8 * time.Second,
	}
	r.onSuccess()
	if r.currentDelay != 500*time.Millisecond {
		t.Errorf("after onSuccess: currentDelay = %v, want 500ms", r.currentDelay)
	}
	r.onSuccess()
	if r.currentDelay != 250*time.Millisecond {
		t.Errorf("after 2nd onSuccess: currentDelay = %v, want 250ms", r.currentDelay)
	}
	// Keep halving — should converge toward 0
	for i := 0; i < 20; i++ {
		r.onSuccess()
	}
	if r.currentDelay > 1*time.Millisecond {
		t.Errorf("after many onSuccess: currentDelay = %v, want < 1ms", r.currentDelay)
	}
}

func TestAdaptiveRateLimiter_OnRateLimited(t *testing.T) {
	r := &adaptiveRateLimiter{
		baseDelay: 500 * time.Millisecond,
		maxDelay:  8 * time.Second,
	}
	// First 429: should set to baseDelay
	r.onRateLimited()
	if r.currentDelay != 500*time.Millisecond {
		t.Errorf("after 1st onRateLimited: currentDelay = %v, want 500ms", r.currentDelay)
	}
	// Second 429: double
	r.onRateLimited()
	if r.currentDelay != 1*time.Second {
		t.Errorf("after 2nd onRateLimited: currentDelay = %v, want 1s", r.currentDelay)
	}
	// Keep doubling up to max
	r.onRateLimited() // 2s
	r.onRateLimited() // 4s
	r.onRateLimited() // 8s
	r.onRateLimited() // capped at 8s
	if r.currentDelay != 8*time.Second {
		t.Errorf("after max onRateLimited: currentDelay = %v, want 8s", r.currentDelay)
	}
}

func TestAdaptiveRateLimiter_Wait(t *testing.T) {
	// Zero delay should return immediately
	r := &adaptiveRateLimiter{}
	ctx := context.Background()
	start := time.Now()
	if err := r.wait(ctx); err != nil {
		t.Fatalf("wait() error = %v", err)
	}
	if elapsed := time.Since(start); elapsed > 10*time.Millisecond {
		t.Errorf("zero delay wait took %v, expected near-instant", elapsed)
	}

	// Cancelled context should return error
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r.currentDelay = 1 * time.Second
	if err := r.wait(ctx); err == nil {
		t.Error("wait() with cancelled context should return error")
	}
}
