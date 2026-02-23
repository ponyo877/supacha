package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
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
	if !bareIDRegex.MatchString(videoID) {
		return nil, fmt.Errorf("invalid video ID: %q", videoID)
	}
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
	body = nil // []byte をGC可能にしてメモリ使用を削減

	apiKey := extractAPIKeyFromYtcfg(html)
	if apiKey == "" {
		return nil, fmt.Errorf("API key not found")
	}

	clientVersion := extractClientVersionFromYtcfg(html)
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

// ytInitialDataJSON は YouTube の ytInitialData から continuation を抽出するための構造体。
type ytInitialDataJSON struct {
	Contents struct {
		TwoColumnWatchNextResults struct {
			ConversationBar struct {
				LiveChatRenderer *liveChatRendererJSON `json:"liveChatRenderer"`
			} `json:"conversationBar"`
		} `json:"twoColumnWatchNextResults"`
	} `json:"contents"`
}

type liveChatRendererJSON struct {
	Continuations []struct {
		ReloadContinuationData *struct {
			Continuation string `json:"continuation"`
		} `json:"reloadContinuationData"`
	} `json:"continuations"`
}

// extractContinuation は HTML 内の ytInitialData JSON ブロックから continuation token を抽出する。
// 1. 構造体パース → 2. 再帰的 liveChatRenderer 検索 → 3. 文字列検索フォールバック の順で試行する。
func extractContinuation(html string) (string, error) {
	jsonStr, err := extractYtInitialData(html)
	if err != nil {
		// ytInitialData が見つからない場合は文字列検索フォールバック
		return extractContinuationByStringSearch(html)
	}

	// 1. 構造体パース
	if token := extractContinuationByStruct(jsonStr); token != "" {
		fmt.Fprintln(os.Stderr, "  (continuation: struct parse)")
		return token, nil
	}

	// 2. 再帰的 liveChatRenderer 検索
	if token := extractContinuationByRecursive(jsonStr); token != "" {
		fmt.Fprintln(os.Stderr, "  (continuation: recursive search)")
		return token, nil
	}

	// 3. 文字列検索フォールバック
	token, err := extractContinuationByStringSearch(jsonStr)
	if err == nil {
		fmt.Fprintln(os.Stderr, "  (continuation: string search fallback)")
	}
	return token, err
}

// extractContinuationByStruct は既知の構造体でパースして continuation を取得する。
func extractContinuationByStruct(jsonStr string) string {
	var data ytInitialDataJSON
	if err := json.Unmarshal([]byte(jsonStr), &data); err != nil {
		return ""
	}
	renderer := data.Contents.TwoColumnWatchNextResults.ConversationBar.LiveChatRenderer
	if renderer == nil {
		return ""
	}
	for _, c := range renderer.Continuations {
		if c.ReloadContinuationData != nil && c.ReloadContinuationData.Continuation != "" {
			return c.ReloadContinuationData.Continuation
		}
	}
	return ""
}

// extractContinuationByRecursive は JSON を再帰的に探索して liveChatRenderer を見つけ、continuation を取得する。
func extractContinuationByRecursive(jsonStr string) string {
	var raw interface{}
	if err := json.Unmarshal([]byte(jsonStr), &raw); err != nil {
		return ""
	}
	renderer := findKey(raw, "liveChatRenderer")
	if renderer == nil {
		return ""
	}
	// liveChatRenderer の中から continuations を探す
	rendererMap, ok := renderer.(map[string]interface{})
	if !ok {
		return ""
	}
	return extractContinuationFromRenderer(rendererMap)
}

// findKey は JSON 構造を再帰的に探索して指定キーの値を返す。
// 深さ制限 (maxFindKeyDepth) でスタックオーバーフローを防ぐ。
const maxFindKeyDepth = 50

func findKey(v interface{}, key string) interface{} {
	return findKeyDepth(v, key, 0)
}

func findKeyDepth(v interface{}, key string, depth int) interface{} {
	if depth >= maxFindKeyDepth {
		return nil
	}
	switch val := v.(type) {
	case map[string]interface{}:
		if found, ok := val[key]; ok {
			return found
		}
		for _, child := range val {
			if found := findKeyDepth(child, key, depth+1); found != nil {
				return found
			}
		}
	case []interface{}:
		for _, item := range val {
			if found := findKeyDepth(item, key, depth+1); found != nil {
				return found
			}
		}
	}
	return nil
}

// extractContinuationFromRenderer は liveChatRenderer の map から reloadContinuationData.continuation を取得する。
func extractContinuationFromRenderer(renderer map[string]interface{}) string {
	conts, ok := renderer["continuations"]
	if !ok {
		return ""
	}
	contsList, ok := conts.([]interface{})
	if !ok {
		return ""
	}
	for _, item := range contsList {
		itemMap, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		reload, ok := itemMap["reloadContinuationData"]
		if !ok {
			continue
		}
		reloadMap, ok := reload.(map[string]interface{})
		if !ok {
			continue
		}
		if token, ok := reloadMap["continuation"].(string); ok && token != "" {
			return token
		}
	}
	return ""
}

// extractContinuationByStringSearch は文字列検索ベースで continuation token を抽出する（最終フォールバック）。
func extractContinuationByStringSearch(s string) (string, error) {
	idx := strings.Index(s, `"liveChatRenderer"`)
	if idx == -1 {
		return "", fmt.Errorf("no live chat data found (not a live stream archive or chat replay is disabled)")
	}

	sub := s[idx:]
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
// ブレース {} のバランスカウントで JSON ブロックの終端を正確に検出する。
func extractYtInitialData(html string) (string, error) {
	const marker = "var ytInitialData = "
	idx := strings.Index(html, marker)
	if idx == -1 {
		return "", fmt.Errorf("ytInitialData not found in page")
	}
	start := idx + len(marker)
	rest := html[start:]
	if len(rest) == 0 || rest[0] != '{' {
		return "", fmt.Errorf("ytInitialData does not start with '{'")
	}

	end := findJSONObjectEnd(rest)
	if end == -1 {
		return "", fmt.Errorf("failed to find end of ytInitialData JSON")
	}
	return rest[:end], nil
}

// findJSONObjectEnd は '{' で始まる文字列の中で、対応する '}' の位置+1を返す。
// JSON 文字列内のブレースはカウントしない。見つからない場合は -1 を返す。
func findJSONObjectEnd(s string) int {
	depth := 0
	inString := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if inString {
			if ch == '\\' {
				i++ // エスケープ文字をスキップ
			} else if ch == '"' {
				inString = false
			}
			continue
		}
		switch ch {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return -1
}

func extractPublishDate(html string) string {
	raw := extractFirst(datePublishedRegex, html)
	if raw == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		// RFC3339 でパースできない場合は先頭10文字を YYYY-MM-DD として検証する
		if len(raw) >= 10 {
			if _, err := time.Parse("2006-01-02", raw[:10]); err == nil {
				return raw[:10]
			}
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

// extractYtcfgBlock は HTML から ytcfg.set({...}) ブロックを抽出する。
func extractYtcfgBlock(html string) string {
	const marker = "ytcfg.set("
	idx := strings.Index(html, marker)
	if idx == -1 {
		return ""
	}
	start := idx + len(marker)
	rest := html[start:]
	if len(rest) == 0 || rest[0] != '{' {
		return ""
	}
	end := findJSONObjectEnd(rest)
	if end == -1 {
		return ""
	}
	return rest[:end]
}

// extractAPIKeyFromYtcfg は ytcfg.set ブロックから INNERTUBE_API_KEY を抽出する。
// 見つからない場合は HTML 全体にフォールバックする。
func extractAPIKeyFromYtcfg(html string) string {
	if block := extractYtcfgBlock(html); block != "" {
		if key := extractFirst(apiKeyRegex, block); key != "" {
			return key
		}
	}
	return extractFirst(apiKeyRegex, html)
}

// extractClientVersionFromYtcfg は ytcfg.set ブロックから clientVersion を抽出する。
// 見つからない場合は HTML 全体にフォールバックする。
func extractClientVersionFromYtcfg(html string) string {
	if block := extractYtcfgBlock(html); block != "" {
		if ver := extractFirst(clientVersionRegex, block); ver != "" {
			return ver
		}
	}
	return extractFirst(clientVersionRegex, html)
}
