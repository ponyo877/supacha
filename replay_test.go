package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestExtractSuperChats(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
			t.Parallel()
			got := nextContinuation(tt.resp)
			if got != tt.want {
				t.Errorf("nextContinuation() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCountActions(t *testing.T) {
	t.Parallel()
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
			t.Parallel()
			got := countActions(tt.resp)
			if got != tt.want {
				t.Errorf("countActions() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestFetchReplayPage(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
	got := buildReplayURL("test&key=injected")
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
	if contains := "test%26key%3Dinjected"; !strings.Contains(got, contains) {
		t.Errorf("buildReplayURL() = %q, want URL-encoded key containing %q", got, contains)
	}
}

func TestAdaptiveRateLimiter_OnSuccess(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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

// --- #13: fetchAllSuperChats テスト ---

func TestFetchAllSuperChats_Pagination(t *testing.T) {
	t.Parallel()

	// 2ページ分のレスポンスを用意: page1 → page2(最終)
	page1 := replayResponse{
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
												AuthorName:         textRun{SimpleText: "Alice"},
											},
										},
									},
								},
							},
						},
					},
				},
				Continuations: []continuationWrapper{
					{LiveChatReplayContinuationData: &continuationData{Continuation: "page2_token"}},
				},
			},
		},
	}
	page2 := replayResponse{
		ContinuationContents: &continuationContents{
			LiveChatContinuation: &liveChatContinuation{
				Actions: []replayAction{
					{
						ReplayChatItemAction: &replayChatItemAction{
							VideoOffsetTimeMsec: "120000",
							Actions: []innerAction{
								{
									AddChatItemAction: &addChatItemAction{
										Item: chatItem{
											LiveChatPaidMessageRenderer: &paidRenderer{
												PurchaseAmountText: textRun{SimpleText: "¥500"},
												AuthorName:         textRun{SimpleText: "Bob"},
											},
										},
									},
								},
							},
						},
					},
				},
				// 次の continuation なし → ページネーション終了
				Continuations: []continuationWrapper{},
			},
		},
	}

	var callCount atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := callCount.Add(1)
		if n == 1 {
			json.NewEncoder(w).Encode(page1)
		} else {
			json.NewEncoder(w).Encode(page2)
		}
	}))
	defer server.Close()

	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme = "http"
		req.URL.Host = server.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(req)
	})
	client := &http.Client{Transport: transport}

	initial := &initialData{
		Continuation:  "page1_token",
		APIKey:        "test_key",
		ClientVersion: "2.999",
	}

	var progressCalls []int
	chats, skipped, err := fetchAllSuperChats(context.Background(), client, initial, func(total int) {
		progressCalls = append(progressCalls, total)
	})
	if err != nil {
		t.Fatalf("fetchAllSuperChats() error = %v", err)
	}
	if skipped != 0 {
		t.Errorf("skipped = %d, want 0", skipped)
	}
	if len(chats) != 2 {
		t.Fatalf("got %d super chats, want 2", len(chats))
	}
	if chats[0].AuthorName != "Alice" || chats[0].Currency != "USD" {
		t.Errorf("chats[0] = %+v, want Alice/USD", chats[0])
	}
	if chats[1].AuthorName != "Bob" || chats[1].Currency != "JPY" {
		t.Errorf("chats[1] = %+v, want Bob/JPY", chats[1])
	}
	if got := callCount.Load(); got != 2 {
		t.Errorf("server called %d times, want 2", got)
	}
	if len(progressCalls) != 2 {
		t.Errorf("onProgress called %d times, want 2", len(progressCalls))
	}
}

func TestFetchAllSuperChats_EmptyContinuation(t *testing.T) {
	t.Parallel()

	initial := &initialData{
		Continuation:  "", // 空の continuation → ループに入らない
		APIKey:        "test_key",
		ClientVersion: "2.999",
	}

	chats, skipped, err := fetchAllSuperChats(context.Background(), nil, initial, nil)
	if err != nil {
		t.Fatalf("fetchAllSuperChats() error = %v", err)
	}
	if len(chats) != 0 {
		t.Errorf("got %d chats, want 0", len(chats))
	}
	if skipped != 0 {
		t.Errorf("skipped = %d, want 0", skipped)
	}
}

func TestFetchAllSuperChats_ContextCancelled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // 即キャンセル

	// limiter.wait が 0 delay で通過する場合は fetchReplayPage に到達する。
	// 確実にキャンセルをテストするため、server を用意する。
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// このハンドラには到達しないはず
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme = "http"
		req.URL.Host = server.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(req)
	})
	client := &http.Client{Transport: transport}

	initial := &initialData{
		Continuation:  "token",
		APIKey:        "key",
		ClientVersion: "2.0",
	}

	_, _, err := fetchAllSuperChats(ctx, client, initial, nil)
	if err == nil {
		t.Fatal("expected error for cancelled context")
	}
}

func TestFetchAllSuperChats_SkippedMessages(t *testing.T) {
	t.Parallel()

	resp := replayResponse{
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
												PurchaseAmountText: textRun{SimpleText: "$5.00"},
												AuthorName:         textRun{SimpleText: "OK"},
											},
										},
									},
								},
								{
									AddChatItemAction: &addChatItemAction{
										Item: chatItem{
											LiveChatPaidMessageRenderer: &paidRenderer{
												PurchaseAmountText: textRun{SimpleText: "INVALID"},
												AuthorName:         textRun{SimpleText: "Bad"},
											},
										},
									},
								},
							},
						},
					},
				},
				Continuations: []continuationWrapper{},
			},
		},
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme = "http"
		req.URL.Host = server.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(req)
	})
	client := &http.Client{Transport: transport}

	initial := &initialData{
		Continuation:  "token",
		APIKey:        "key",
		ClientVersion: "2.0",
	}

	chats, skipped, err := fetchAllSuperChats(context.Background(), client, initial, nil)
	if err != nil {
		t.Fatalf("fetchAllSuperChats() error = %v", err)
	}
	if len(chats) != 1 {
		t.Errorf("got %d chats, want 1", len(chats))
	}
	if skipped != 1 {
		t.Errorf("skipped = %d, want 1", skipped)
	}
}

// --- #14: doReplayRequest 429 リトライテスト ---

func TestDoReplayRequest_429Retry(t *testing.T) {
	t.Parallel()

	_, retry, rateLimited, err := doReplayRequestWithServer(t, http.StatusTooManyRequests)
	if err == nil {
		t.Fatal("expected error for 429")
	}
	if !retry {
		t.Error("expected retry=true for 429")
	}
	if !rateLimited {
		t.Error("expected rateLimited=true for 429")
	}
	if !strings.Contains(err.Error(), "429") {
		t.Errorf("error should mention 429, got: %v", err)
	}
}

func TestDoReplayRequest_500NoRetry(t *testing.T) {
	t.Parallel()

	_, retry, rateLimited, err := doReplayRequestWithServer(t, http.StatusInternalServerError)
	if err == nil {
		t.Fatal("expected error for 500")
	}
	if retry {
		t.Error("expected retry=false for 500")
	}
	if rateLimited {
		t.Error("expected rateLimited=false for 500")
	}
}

func TestDoReplayRequest_502Retry(t *testing.T) {
	t.Parallel()

	_, retry, rateLimited, err := doReplayRequestWithServer(t, http.StatusBadGateway)
	if err == nil {
		t.Fatal("expected error for 502")
	}
	if !retry {
		t.Error("expected retry=true for 502")
	}
	if rateLimited {
		t.Error("expected rateLimited=false for 502")
	}
	if !strings.Contains(err.Error(), "502") {
		t.Errorf("error should mention 502, got: %v", err)
	}
}

func TestDoReplayRequest_503Retry(t *testing.T) {
	t.Parallel()

	_, retry, rateLimited, err := doReplayRequestWithServer(t, http.StatusServiceUnavailable)
	if err == nil {
		t.Fatal("expected error for 503")
	}
	if !retry {
		t.Error("expected retry=true for 503")
	}
	if rateLimited {
		t.Error("expected rateLimited=false for 503")
	}
	if !strings.Contains(err.Error(), "503") {
		t.Errorf("error should mention 503, got: %v", err)
	}
}

func TestDoReplayRequest_Success(t *testing.T) {
	t.Parallel()

	resp := replayResponse{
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
												PurchaseAmountText: textRun{SimpleText: "$1.00"},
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

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	apiURL := server.URL
	result, retry, rateLimited, err := doReplayRequest(context.Background(), server.Client(), apiURL, []byte(`{}`))
	if err != nil {
		t.Fatalf("doReplayRequest() error = %v", err)
	}
	if retry {
		t.Error("expected retry=false for success")
	}
	if rateLimited {
		t.Error("expected rateLimited=false for success")
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	lc := result.liveChatContinuation()
	if lc == nil || len(lc.Actions) != 1 {
		t.Errorf("expected 1 action, got %v", lc)
	}
}

func TestDoReplayRequest_NetworkError(t *testing.T) {
	t.Parallel()

	// 接続できないアドレスで NetworkError を発生させる
	_, retry, rateLimited, err := doReplayRequest(context.Background(), http.DefaultClient, "http://127.0.0.1:1", []byte(`{}`))
	if err == nil {
		t.Fatal("expected error for network failure")
	}
	if !retry {
		t.Error("expected retry=true for network error")
	}
	if rateLimited {
		t.Error("expected rateLimited=false for network error")
	}
}

func TestFetchReplayPage_429RetryThenSuccess(t *testing.T) {
	t.Parallel()

	successResp := replayResponse{
		ContinuationContents: &continuationContents{
			LiveChatContinuation: &liveChatContinuation{
				Actions: []replayAction{},
				Continuations: []continuationWrapper{
					{LiveChatReplayContinuationData: &continuationData{Continuation: "next"}},
				},
			},
		},
	}

	var callCount atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := callCount.Add(1)
		if n <= 2 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		json.NewEncoder(w).Encode(successResp)
	}))
	defer server.Close()

	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme = "http"
		req.URL.Host = server.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(req)
	})
	client := &http.Client{Transport: transport}

	limiter := &adaptiveRateLimiter{
		baseDelay: 1 * time.Millisecond, // テスト用に短縮
		maxDelay:  10 * time.Millisecond,
	}
	resp, next, err := fetchReplayPage(context.Background(), client, "key", "2.0", "cont", limiter)
	if err != nil {
		t.Fatalf("fetchReplayPage() error = %v", err)
	}
	if next != "next" {
		t.Errorf("next = %q, want %q", next, "next")
	}
	if resp == nil {
		t.Fatal("expected non-nil response")
	}
	if got := callCount.Load(); got != 3 {
		t.Errorf("server called %d times, want 3 (2 x 429, 1 x 200)", got)
	}
}

func TestFetchReplayPage_ExhaustedRetries(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()

	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme = "http"
		req.URL.Host = server.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(req)
	})
	client := &http.Client{Transport: transport}

	limiter := &adaptiveRateLimiter{
		baseDelay: 1 * time.Millisecond,
		maxDelay:  10 * time.Millisecond,
	}
	_, _, err := fetchReplayPage(context.Background(), client, "key", "2.0", "cont", limiter)
	if err == nil {
		t.Fatal("expected error after exhausted retries")
	}
	if !strings.Contains(err.Error(), "failed after") {
		t.Errorf("error should mention 'failed after', got: %v", err)
	}
}

// doReplayRequestWithServer はテスト用ヘルパー。指定ステータスコードを返すサーバーで doReplayRequest を呼ぶ。
func doReplayRequestWithServer(t *testing.T, statusCode int) (*replayResponse, bool, bool, error) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(statusCode)
	}))
	defer server.Close()

	return doReplayRequest(context.Background(), server.Client(), server.URL, []byte(`{}`))
}
