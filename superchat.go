package main

import (
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	prefixAmountRegex = regexp.MustCompile(`^([^\d\s,.\-]+)\s*([\d,]+\.?\d*)$`)
	suffixAmountRegex = regexp.MustCompile(`^([\d,]+\.?\d*)\s*([^\d\s,.\-]+)$`)
)

// superChat はスーパーチャット1件を表す。
// Amount は概算表示目的のため float64 を使用している。精密な金銭処理には不適切。
type superChat struct {
	Currency   string
	Amount     float64
	AuthorName string
	OffsetMsec int64
}

func parseAmount(text string) (currency string, amount float64, err error) {
	text = strings.TrimSpace(text)
	sym, numStr, ok := matchAmountPrefix(text)
	if !ok {
		sym, numStr, ok = matchAmountSuffix(text)
	}
	if !ok {
		return "", 0, fmt.Errorf("cannot parse: %q", text)
	}
	numStr = strings.ReplaceAll(numStr, ",", "")
	amount, err = strconv.ParseFloat(numStr, 64)
	if err != nil {
		return "", 0, fmt.Errorf("invalid number: %q", numStr)
	}
	currency, ok = symbolToCurrency[sym]
	if !ok {
		currency = sym
	}
	if amount == 0 {
		return "", 0, fmt.Errorf("zero amount: %q", text)
	}
	return currency, amount, nil
}

func matchAmountPrefix(text string) (symbol, number string, ok bool) {
	m := prefixAmountRegex.FindStringSubmatch(text)
	if m == nil {
		return "", "", false
	}
	return strings.TrimSpace(m[1]), m[2], true
}

func matchAmountSuffix(text string) (symbol, number string, ok bool) {
	m := suffixAmountRegex.FindStringSubmatch(text)
	if m == nil {
		return "", "", false
	}
	return strings.TrimSpace(m[2]), m[1], true
}

func (sc superChat) toJPY() float64 {
	rate, ok := getJPYRate(sc.Currency)
	if !ok {
		return 0
	}
	return sc.Amount * rate
}

func warnUnknownCurrencies(w io.Writer, superChats []superChat) {
	unknown := make(map[string]int)
	for _, sc := range superChats {
		if _, ok := getJPYRate(sc.Currency); !ok {
			unknown[sc.Currency]++
		}
	}
	currencies := make([]string, 0, len(unknown))
	for cur := range unknown {
		currencies = append(currencies, cur)
	}
	sort.Strings(currencies)
	for _, cur := range currencies {
		fmt.Fprintf(w, "Warning: unknown currency %q (%d chats) - JPY conversion may be inaccurate\n", cur, unknown[cur])
	}
}
