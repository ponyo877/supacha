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

type adaptiveRateLimiter struct {
	currentDelay time.Duration
	baseDelay    time.Duration // initial backoff on first 429 (e.g. 500ms)
	maxDelay     time.Duration // cap (e.g. 8s)
}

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

type extractResult struct {
	chats      []superChat
	skipped    int
	numActions int
}

func fetchAllSuperChats(ctx context.Context, client *http.Client, w io.Writer, initial *initialData, onProgress func(totalMessages int)) ([]superChat, error) {
	all := make([]superChat, 0, 256)
	continuation := initial.Continuation
	totalMessages := 0
	totalSkipped := 0
	limiter := &adaptiveRateLimiter{
		baseDelay: 500 * time.Millisecond,
		maxDelay:  8 * time.Second,
	}

	// Pipeline: run extraction concurrently with the next fetch
	resultCh := make(chan extractResult, 1)
	pendingExtract := false

	collectPending := func() {
		if !pendingExtract {
			return
		}
		r := <-resultCh
		all = append(all, r.chats...)
		totalSkipped += r.skipped
		totalMessages += r.numActions
		if onProgress != nil {
			onProgress(totalMessages)
		}
		pendingExtract = false
	}

	for continuation != "" {
		if err := limiter.wait(ctx); err != nil {
			collectPending()
			return all, err
		}
		resp, next, err := fetchReplayPage(ctx, client, initial.APIKey, initial.ClientVersion, continuation, limiter)
		if err != nil {
			collectPending()
			return all, fmt.Errorf("failed to fetch chat replay: %w", err)
		}

		// Collect previous extraction before starting a new one
		collectPending()

		// Start extraction in background while next fetch proceeds
		pendingExtract = true
		go func(r *replayResponse) {
			defer func() {
				if rv := recover(); rv != nil {
					resultCh <- extractResult{}
				}
			}()
			chats, skipped := extractSuperChats(r)
			resultCh <- extractResult{
				chats:      chats,
				skipped:    skipped,
				numActions: countActions(r),
			}
		}(resp)

		continuation = next
	}

	// Collect final extraction
	collectPending()

	if totalSkipped > 0 {
		fmt.Fprintf(w, "Warning: %d chat messages could not be parsed and were skipped\n", totalSkipped)
	}

	return all, nil
}

func fetchReplayPage(ctx context.Context, client *http.Client, apiKey, clientVersion, continuation string, limiter *adaptiveRateLimiter) (*replayResponse, string, error) {
	apiURL, err := buildReplayURL(apiKey)
	if err != nil {
		return nil, "", fmt.Errorf("failed to build API URL: %w", err)
	}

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
			wait := time.Duration(1<<uint(attempt-1)) * time.Second
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, "", ctx.Err()
			case <-timer.C:
			}
		}
		replay, retry, err := doReplayRequest(ctx, client, apiURL, jsonBody, limiter)
		if err != nil {
			lastErr = err
			if retry {
				continue
			}
			return nil, "", err
		}
		next := nextContinuation(replay)
		return replay, next, nil
	}

	return nil, "", fmt.Errorf("failed after %d attempts: %w", maxAttempts, lastErr)
}

func doReplayRequest(ctx context.Context, client *http.Client, apiURL string, jsonBody []byte, limiter *adaptiveRateLimiter) (replay *replayResponse, retry bool, err error) {
	req, err := http.NewRequestWithContext(ctx, "POST", apiURL, bytes.NewReader(jsonBody))
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgent)

	resp, err := client.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests {
		limiter.onRateLimited()
		return nil, true, fmt.Errorf("YouTube API returned HTTP %d", resp.StatusCode)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("YouTube API returned HTTP %d", resp.StatusCode)
	}

	var result replayResponse
	dec := json.NewDecoder(io.LimitReader(resp.Body, maxResponseSize))
	if err := dec.Decode(&result); err != nil {
		return nil, false, fmt.Errorf("JSON parse error: %w", err)
	}
	limiter.onSuccess()
	return &result, false, nil
}

func buildReplayURL(apiKey string) (string, error) {
	u, err := url.Parse("https://www.youtube.com/youtubei/v1/live_chat/get_live_chat_replay")
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("key", apiKey)
	q.Set("prettyPrint", "false")
	u.RawQuery = q.Encode()
	return u.String(), nil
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
