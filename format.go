package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

func formatOffset(msec int64) string {
	if msec == math.MinInt64 {
		msec++ // -math.MinInt64 はオーバーフローするため1加算して回避 (1ms の誤差)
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
	return (r >= 0x1100 && r <= 0x115f) ||
		r == 0x2329 || r == 0x232a ||
		(r >= 0x2e80 && r <= 0x303e) ||
		(r >= 0x3040 && r <= 0x33bf) ||
		(r >= 0x3400 && r <= 0x4dbf) ||
		(r >= 0x4e00 && r <= 0xa4cf) ||
		(r >= 0xac00 && r <= 0xd7a3) ||
		(r >= 0xf900 && r <= 0xfaff) ||
		(r >= 0xfe10 && r <= 0xfe6f) ||
		(r >= 0xff01 && r <= 0xff60) ||
		(r >= 0xffe0 && r <= 0xffe6) ||
		(r >= 0x20000 && r <= 0x2fa1f) ||
		(r >= 0x1f300 && r <= 0x1f9ff) ||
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
