package main

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

const (
	defaultTopN     = 20
	nameColumnWidth = 18
)

type rankedEntry struct {
	sc       superChat
	jpyValue float64
}

func printRanking(w io.Writer, superChats []superChat) {
	entries := make([]rankedEntry, len(superChats))
	for i, sc := range superChats {
		entries[i] = rankedEntry{sc, sc.toJPY()}
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].jpyValue > entries[j].jpyValue
	})

	top := defaultTopN
	if len(entries) < top {
		top = len(entries)
	}

	nameWidth := nameColumnWidth
	fmt.Fprintf(w, "=== Super Chat Ranking TOP%d ===\n", top)
	fmt.Fprintf(w, "  %3s  %10s  %10s  %s  %6s\n",
		"#", "JPY", "Original", padRight("User", nameWidth), "Time")
	fmt.Fprintf(w, "  %s  %s  %s  %s  %s\n",
		strings.Repeat("─", 3),
		strings.Repeat("─", 10),
		strings.Repeat("─", 10),
		strings.Repeat("─", nameWidth),
		strings.Repeat("─", 6))

	for i := 0; i < top; i++ {
		e := entries[i]
		jpyStr := "¥" + formatWithCommas(e.jpyValue, 0)
		origStr := formatAmount(e.sc.Currency, e.sc.Amount)
		name := e.sc.AuthorName
		if displayWidth(name) > nameWidth {
			name = truncateToWidth(name, nameWidth)
		}
		timeStr := formatOffset(e.sc.OffsetMsec)
		fmt.Fprintf(w, "  %3d  %s  %s  %s  %s\n",
			i+1,
			padLeft(jpyStr, 10),
			padLeft(origStr, 10),
			padRight(name, nameWidth),
			padLeft(timeStr, 6))
	}
	fmt.Fprintln(w)
}

func printSummary(w io.Writer, superChats []superChat) {
	totals := make(map[string]float64)
	counts := make(map[string]int)
	var jpyTotal float64
	for _, sc := range superChats {
		totals[sc.Currency] += sc.Amount
		counts[sc.Currency]++
		jpyTotal += sc.toJPY()
	}

	currencies := make([]string, 0, len(totals))
	for c := range totals {
		currencies = append(currencies, c)
	}
	sort.Strings(currencies)

	fmt.Fprintln(w, "=== Summary by Currency ===")
	for _, c := range currencies {
		fmt.Fprintf(w, "  %s: %s (%d)\n", c, formatAmount(c, totals[c]), counts[c])
	}
	fmt.Fprintln(w, strings.Repeat("-", 32))

	usdRate := jpyRates["USD"]
	if usdRate == 0 {
		usdRate = 1
	}
	usdTotal := jpyTotal / usdRate
	fmt.Fprintf(w, "  Total: %d super chats (USD: $%s, JPY: ¥%s)\n",
		len(superChats), formatWithCommas(usdTotal, 2), formatWithCommas(jpyTotal, 0))
	fmt.Fprintln(w, "  * Exchange rates are approximate")
}
