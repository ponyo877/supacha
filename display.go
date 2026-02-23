package main

import (
	"fmt"
	"io"
	"math"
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

func superChatNoun(n int) string {
	if n == 1 {
		return "super chat"
	}
	return "super chats"
}

func printRanking(w io.Writer, superChats []superChat, rates *ExchangeRates) {
	entries := make([]rankedEntry, len(superChats))
	for i, sc := range superChats {
		entries[i] = rankedEntry{sc, sc.toJPY(rates)}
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

func printSummary(w io.Writer, superChats []superChat, rates *ExchangeRates) {
	totals := make(map[string]float64)
	counts := make(map[string]int)
	currencyJPY := make(map[string]float64)
	var totalJPY float64
	unconvertedCount := 0
	for _, sc := range superChats {
		totals[sc.Currency] += sc.Amount
		counts[sc.Currency]++
		jpyVal := sc.toJPY(rates)
		currencyJPY[sc.Currency] += jpyVal
		totalJPY += jpyVal
		if jpyVal == 0 && sc.Amount > 0 {
			unconvertedCount++
		}
	}

	hasNonUSD := false
	currencies := make([]string, 0, len(totals))
	for c := range totals {
		currencies = append(currencies, c)
		if c != "USD" {
			hasNonUSD = true
		}
	}
	sort.Strings(currencies)

	fmt.Fprintln(w, "=== Summary by Currency ===")
	for _, c := range currencies {
		fmt.Fprintf(w, "  %s: %s (%d)\n", c, formatAmount(c, totals[c]), counts[c])
	}
	fmt.Fprintln(w, strings.Repeat("-", 32))

	if len(superChats) == 0 {
		return
	}

	totalCount := len(superChats)

	// Total line
	usdRate, hasUSD := rates.GetJPYRate("USD")
	if !hasUSD || usdRate == 0 {
		// USD レートがない場合は JPY 合計のみ表示
		jpyStr := formatAmount("JPY", math.Round(totalJPY))
		fmt.Fprintf(w, "  Total: %d %s (JPY: %s)\n", totalCount, superChatNoun(totalCount), jpyStr)
		if unconvertedCount > 0 {
			fmt.Fprintf(w, "  * %d chats excluded from total (unknown currency)\n", unconvertedCount)
		}
		return
	}
	totalUSD := totalJPY / usdRate

	// Find non-USD currency with largest JPY-equivalent total.
	type currencyTotal struct {
		code   string
		jpyVal float64
	}
	var candidates []currencyTotal
	for c, jpyVal := range currencyJPY {
		if c != "USD" && jpyVal > 0 {
			candidates = append(candidates, currencyTotal{c, jpyVal})
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].jpyVal != candidates[j].jpyVal {
			return candidates[i].jpyVal > candidates[j].jpyVal
		}
		return candidates[i].code < candidates[j].code // alphabetical tie-break
	})
	var secondCurrency string
	if len(candidates) > 0 {
		secondCurrency = candidates[0].code
	}

	usdStr := formatAmount("USD", totalUSD)

	if secondCurrency == "" {
		fmt.Fprintf(w, "  Total: %d %s (USD: %s)\n", totalCount, superChatNoun(totalCount), usdStr)
	} else {
		secondRate, _ := rates.GetJPYRate(secondCurrency)
		var secondTotal float64
		if secondRate > 0 {
			secondTotal = totalJPY / secondRate
		}
		secondStr := formatAmount(secondCurrency, secondTotal)
		fmt.Fprintf(w, "  Total: %d %s (USD: %s, %s: %s)\n",
			totalCount, superChatNoun(totalCount), usdStr, secondCurrency, secondStr)
	}

	if unconvertedCount > 0 {
		fmt.Fprintf(w, "  * %d chats excluded from total (unknown currency)\n", unconvertedCount)
	}

	if hasNonUSD {
		fmt.Fprintln(w, "  * Exchange rates are approximate")
	}
}
