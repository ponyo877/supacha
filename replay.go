package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const maxAttempts = 4

// adaptiveRateLimiter はレートリミット検出時にバックオフを調整するリミッター。
// このタイプは並行安全ではなく、単一ゴルーチンからのみ使用すること。
type adaptiveRateLimiter struct {
	currentDelay time.Duration
	baseDelay    time.Duration // initial backoff on first 429 (e.g. 500ms)
	maxDelay     time.Duration // cap (e.g. 8s)
}

// onSuccess はリクエスト成功時にディレイを半減する。
// 整数除算により最終的にゼロに収束し、遅延なしの状態に戻る。
// これは意図的な設計: 連続成功はレートリミットが解消されたことを意味するため、
// 最小遅延フロアは設けない。
func (r *adaptiveRateLimiter) onSuccess() {
	r.currentDelay /= 2
}

func (r *adaptiveRateLimiter) onRateLimited() {
	if r.currentDelay == 0 {
		r.currentDelay = r.baseDelay
	} else {
		r.currentDelay *= 2
	}
	if r.currentDelay > r.maxDelay {
		r.currentDelay = r.maxDelay
	}
}

func (r *adaptiveRateLimiter) wait(ctx context.Context) error {
	if r.currentDelay == 0 {
		return nil
	}
	timer := time.NewTimer(r.currentDelay)
	select {
	case <-ctx.Done():
		timer.Stop()
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// fetchAllSuperChats はチャットリプレイの全ページからスーパーチャットを抽出する。
// skipped は金額パース不能でスキップされたメッセージ数を返す。
func fetchAllSuperChats(ctx context.Context, client *http.Client, initial *initialData, onProgress func(totalMessages int)) (superChats []superChat, skipped int, err error) {
	all := make([]superChat, 0, 256)
	continuation := initial.Continuation
	totalMessages := 0
	totalSkipped := 0
	limiter := &adaptiveRateLimiter{
		baseDelay: 500 * time.Millisecond,
		maxDelay:  8 * time.Second,
	}

	for continuation != "" {
		if err := limiter.wait(ctx); err != nil {
			return all, totalSkipped, err
		}
		resp, next, err := fetchReplayPage(ctx, client, initial.APIKey, initial.ClientVersion, continuation, limiter)
		if err != nil {
			return all, totalSkipped, fmt.Errorf("failed to fetch chat replay: %w", err)
		}

		chats, skippedPage := extractSuperChats(resp)
		all = append(all, chats...)
		totalSkipped += skippedPage
		totalMessages += countActions(resp)
		if onProgress != nil {
			onProgress(totalMessages)
		}

		continuation = next
	}

	return all, totalSkipped, nil
}

func fetchReplayPage(ctx context.Context, client *http.Client, apiKey, clientVersion, continuation string, limiter *adaptiveRateLimiter) (*replayResponse, string, error) {
	apiURL := buildReplayURL(apiKey)

	body := replayRequest{
		Context: replayContext{
			Client: replayClient{
				ClientName:    "WEB",
				ClientVersion: clientVersion,
			},
		},
		Continuation: continuation,
	}
	jsonBody, err := json.Marshal(body)
	if err != nil {
		return nil, "", err
	}

	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			if err := limiter.wait(ctx); err != nil {
				return nil, "", err
			}
		}
		replay, retry, rateLimited, err := doReplayRequest(ctx, client, apiURL, jsonBody)
		if err != nil {
			lastErr = err
			if retry {
				if rateLimited {
					limiter.onRateLimited()
				}
				continue
			}
			return nil, "", err
		}
		limiter.onSuccess()
		next := nextContinuation(replay)
		return replay, next, nil
	}

	return nil, "", fmt.Errorf("failed after %d attempts: %w", maxAttempts, lastErr)
}

func doReplayRequest(ctx context.Context, client *http.Client, apiURL string, jsonBody []byte) (replay *replayResponse, retry bool, rateLimited bool, err error) {
	req, err := http.NewRequestWithContext(ctx, "POST", apiURL, bytes.NewReader(jsonBody))
	if err != nil {
		return nil, false, false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgent)

	resp, err := client.Do(req)
	if err != nil {
		return nil, true, false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, true, true, fmt.Errorf("YouTube API returned HTTP %d", resp.StatusCode)
	}

	if resp.StatusCode == http.StatusBadGateway || resp.StatusCode == http.StatusServiceUnavailable {
		return nil, true, false, fmt.Errorf("YouTube API returned HTTP %d", resp.StatusCode)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, false, false, fmt.Errorf("YouTube API returned HTTP %d", resp.StatusCode)
	}

	var result replayResponse
	dec := json.NewDecoder(io.LimitReader(resp.Body, maxYouTubeResponseSize))
	if err := dec.Decode(&result); err != nil {
		return nil, false, false, fmt.Errorf("JSON parse error: %w", err)
	}
	return &result, false, false, nil
}

func buildReplayURL(apiKey string) string {
	u, err := url.Parse("https://www.youtube.com/youtubei/v1/live_chat/get_live_chat_replay")
	if err != nil {
		panic("invalid hardcoded URL: " + err.Error())
	}
	q := u.Query()
	q.Set("key", apiKey)
	q.Set("prettyPrint", "false")
	u.RawQuery = q.Encode()
	return u.String()
}

func nextContinuation(resp *replayResponse) string {
	lc := resp.liveChatContinuation()
	if lc == nil {
		return ""
	}
	for _, c := range lc.Continuations {
		if c.LiveChatReplayContinuationData != nil {
			return c.LiveChatReplayContinuationData.Continuation
		}
	}
	return ""
}

func extractSuperChats(resp *replayResponse) (chats []superChat, skipped int) {
	lc := resp.liveChatContinuation()
	if lc == nil {
		return nil, 0
	}

	chats = make([]superChat, 0, 8)
	for _, action := range lc.Actions {
		if action.ReplayChatItemAction == nil {
			continue
		}
		offsetMsec, err := strconv.ParseInt(action.ReplayChatItemAction.VideoOffsetTimeMsec, 10, 64)
		if err != nil {
			offsetMsec = 0
		}
		for _, inner := range action.ReplayChatItemAction.Actions {
			if inner.AddChatItemAction == nil {
				continue
			}
			renderer := inner.AddChatItemAction.Item.paidRenderer()
			if renderer == nil {
				continue
			}
			currency, amount, err := parseAmount(renderer.PurchaseAmountText.SimpleText)
			if err != nil {
				skipped++
				continue
			}
			chats = append(chats, superChat{
				Currency:   currency,
				Amount:     amount,
				AuthorName: renderer.AuthorName.SimpleText,
				OffsetMsec: offsetMsec,
			})
		}
	}
	return chats, skipped
}

func countActions(resp *replayResponse) int {
	lc := resp.liveChatContinuation()
	if lc == nil {
		return 0
	}
	return len(lc.Actions)
}
