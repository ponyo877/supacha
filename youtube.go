package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const (
	userAgent       = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	maxResponseSize = 10 << 20 // 10MB
)

var (
	videoIDRegex       = regexp.MustCompile(`(?:watch\?v=|youtu\.be/|live/)([a-zA-Z0-9_-]{11})`)
	bareIDRegex        = regexp.MustCompile(`^[a-zA-Z0-9_-]{11}$`)
	apiKeyRegex        = regexp.MustCompile(`"INNERTUBE_API_KEY"\s*:\s*"([^"]+)"`)
	clientVersionRegex = regexp.MustCompile(`"clientVersion"\s*:\s*"([^"]+)"`)
	continuationRegex  = regexp.MustCompile(`"continuation"\s*:\s*"([^"]+)"`)
	datePublishedRegex = regexp.MustCompile(`itemprop="datePublished"\s+content="([^"]+)"`)
)

type initialData struct {
	Continuation  string
	APIKey        string
	ClientVersion string
	PublishDate   string // "YYYY-MM-DD" format; empty if not found
}

func extractVideoID(rawURL string) (string, error) {
	rawURL = strings.TrimSpace(rawURL)
	m := videoIDRegex.FindStringSubmatch(rawURL)
	if m != nil {
		return m[1], nil
	}
	if bareIDRegex.MatchString(rawURL) {
		return rawURL, nil
	}
	return "", fmt.Errorf("invalid YouTube URL: %s", rawURL)
}

func fetchInitialData(ctx context.Context, client *http.Client, videoID string) (*initialData, error) {
	url := fmt.Sprintf("https://www.youtube.com/watch?v=%s", videoID)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Language", "ja")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("YouTube returned HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize))
	if err != nil {
		return nil, err
	}
	html := string(body)

	apiKey := extractFirst(apiKeyRegex, html)
	if apiKey == "" {
		return nil, fmt.Errorf("API key not found")
	}

	clientVersion := extractFirst(clientVersionRegex, html)
	if clientVersion == "" {
		return nil, fmt.Errorf("client version not found")
	}

	continuation, err := extractContinuation(html)
	if err != nil {
		return nil, err
	}

	publishDate := extractPublishDate(html)

	return &initialData{
		Continuation:  continuation,
		APIKey:        apiKey,
		ClientVersion: clientVersion,
		PublishDate:   publishDate,
	}, nil
}

// extractContinuation は HTML 内の ytInitialData JSON ブロックから continuation token を抽出する。
func extractContinuation(html string) (string, error) {
	jsonStr, err := extractYtInitialData(html)
	if err != nil {
		// ytInitialData が見つからない場合は HTML 全体にフォールバック
		jsonStr = html
	}

	idx := strings.Index(jsonStr, `"liveChatRenderer"`)
	if idx == -1 {
		return "", fmt.Errorf("no live chat data found (not a live stream archive or chat replay is disabled)")
	}

	sub := jsonStr[idx:]
	reloadIdx := strings.Index(sub, `"reloadContinuationData"`)
	if reloadIdx == -1 {
		return "", fmt.Errorf("continuation token not found")
	}

	sub = sub[reloadIdx:]
	m := continuationRegex.FindStringSubmatch(sub)
	if m == nil {
		return "", fmt.Errorf("failed to extract continuation token")
	}
	return m[1], nil
}

// extractYtInitialData は HTML から ytInitialData の JSON ブロックを抽出する。
func extractYtInitialData(html string) (string, error) {
	const marker = "var ytInitialData = "
	idx := strings.Index(html, marker)
	if idx == -1 {
		return "", fmt.Errorf("ytInitialData not found in page")
	}
	start := idx + len(marker)
	rest := html[start:]
	end := strings.Index(rest, ";</script>")
	if end == -1 {
		end = strings.Index(rest, ";")
		if end == -1 {
			return "", fmt.Errorf("failed to find end of ytInitialData")
		}
	}
	return rest[:end], nil
}

func extractPublishDate(html string) string {
	raw := extractFirst(datePublishedRegex, html)
	if raw == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		// RFC3339 でパースできない場合は先頭10文字を試す (YYYY-MM-DD)
		if len(raw) >= 10 {
			return raw[:10]
		}
		return ""
	}
	return t.Format("2006-01-02")
}

func extractFirst(re *regexp.Regexp, s string) string {
	m := re.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	return m[1]
}
