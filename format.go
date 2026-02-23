package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"golang.org/x/text/width"
)

func formatOffset(msec int64) string {
	if msec == math.MinInt64 {
		// math.MinInt64 は符号反転時にオーバーフローする唯一の値。
		// チャットオフセットとして実際に発生することはないが、
		// 防御的に 1 を加算して安全に処理する（最大 1ms の誤差）。
		msec++
	}
	if msec < 0 {
		return "-" + formatOffset(-msec)
	}
	sec := msec / 1000
	m := sec / 60
	s := sec % 60
	return fmt.Sprintf("%d:%02d", m, s)
}

func formatWithCommas(n float64, decimals int) string {
	s := strconv.FormatFloat(n, 'f', decimals, 64)

	negative := false
	if len(s) > 0 && s[0] == '-' {
		negative = true
		s = s[1:]
	}

	parts := strings.SplitN(s, ".", 2)
	intPart := parts[0]

	var buf strings.Builder
	if negative {
		buf.WriteByte('-')
	}
	start := len(intPart) % 3
	if start == 0 && len(intPart) > 0 {
		start = 3
	}
	buf.WriteString(intPart[:start])
	for i := start; i < len(intPart); i += 3 {
		buf.WriteByte(',')
		buf.WriteString(intPart[i : i+3])
	}
	if len(parts) > 1 {
		buf.WriteByte('.')
		buf.WriteString(parts[1])
	}
	return buf.String()
}

func displayWidth(s string) int {
	w := 0
	for _, r := range s {
		if isWide(r) {
			w += 2
		} else {
			w++
		}
	}
	return w
}

func isWide(r rune) bool {
	p := width.LookupRune(r).Kind()
	if p == width.EastAsianWide || p == width.EastAsianFullwidth {
		return true
	}
	// エモジは多くのターミナルで全角表示される
	return isEmoji(r)
}

// isEmoji は主要な Emoji 範囲のみをカバーする簡易判定。
// 対象: Emoticons (U+1F300-U+1F9FF), Supplemental Symbols (U+1FA00-U+1FA6F),
//
//	Symbols Extended-A (U+1FA70-U+1FAFF)
//
// 非対象: Miscellaneous Symbols (U+2600-U+26FF), Dingbats (U+2700-U+27BF),
//
//	Variation Selectors, ZWJ シーケンス等
//
// ターミナル表示幅の近似が目的であり、完全な Emoji 判定ではない。
func isEmoji(r rune) bool {
	return (r >= 0x1f300 && r <= 0x1f9ff) ||
		(r >= 0x1fa00 && r <= 0x1fa6f) ||
		(r >= 0x1fa70 && r <= 0x1faff)
}

func padRight(s string, width int) string {
	gap := width - displayWidth(s)
	if gap <= 0 {
		return s
	}
	return s + strings.Repeat(" ", gap)
}

func padLeft(s string, width int) string {
	gap := width - displayWidth(s)
	if gap <= 0 {
		return s
	}
	return strings.Repeat(" ", gap) + s
}

func truncateToWidth(s string, width int) string {
	if displayWidth(s) <= width {
		return s
	}
	const ellipsis = "…"
	ellipsisWidth := displayWidth(ellipsis)
	// width が省略記号の幅未満なら表示できないので空文字列を返す
	if width < ellipsisWidth {
		return ""
	}
	w := 0
	for i, r := range s {
		rw := 1
		if isWide(r) {
			rw = 2
		}
		if w+rw > width-ellipsisWidth {
			return s[:i] + ellipsis
		}
		w += rw
	}
	return s
}
