package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sync"
)

type currencyDef struct {
	Symbol      string
	ZeroDecimal bool
}

// currencyDefs は通貨のシンボルと表示設定を定義する。
var currencyDefs = map[string]currencyDef{
	"USD": {"$", false},
	"EUR": {"€", false},
	"JPY": {"¥", true}, // ¥ は CNY(中国元) でも使用されるが、YouTube Super Chat では JPY として扱う
	"GBP": {"£", false},
	"INR": {"₹", false},
	"KRW": {"₩", true},
	"CAD": {"CA$", false},
	"AUD": {"A$", false},
	"HKD": {"HK$", false},
	"TWD": {"NT$", false},
	"BRL": {"R$", false},
	"MXN": {"MX$", false},
	"NZD": {"NZ$", false},
	"PHP": {"₱", false},
	"ILS": {"₪", false},
	"THB": {"฿", false},
}

// 以下のマップは init() で一度だけ初期化され、以降は読み取り専用として扱う。
var (
	symbolToCurrency map[string]string
	currencyToSymbol map[string]string
)

// jpyRates は sync.RWMutex で保護する。アクセスは getJPYRate / setJPYRates 経由で行うこと。
var (
	jpyRatesMu sync.RWMutex
	jpyRates   map[string]float64
)

func init() {
	symbolToCurrency = make(map[string]string, len(currencyDefs))
	currencyToSymbol = make(map[string]string, len(currencyDefs))
	for code, def := range currencyDefs {
		symbolToCurrency[def.Symbol] = code
		currencyToSymbol[code] = def.Symbol
	}
	// fetchJPYRates が失敗しても JPY だけは変換できるようにしておく
	jpyRates = map[string]float64{"JPY": 1}
}

// getJPYRate は指定通貨の JPY レートを返す。未登録の場合は 0, false を返す。
func getJPYRate(currency string) (float64, bool) {
	jpyRatesMu.RLock()
	defer jpyRatesMu.RUnlock()
	rate, ok := jpyRates[currency]
	return rate, ok
}

// setJPYRates は jpyRates を一括で置き換える。
func setJPYRates(rates map[string]float64) {
	jpyRatesMu.Lock()
	defer jpyRatesMu.Unlock()
	jpyRates = rates
}

type frankfurterResponse struct {
	Rates map[string]float64 `json:"rates"`
}

var dateRegex = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// fetchJPYRates は Frankfurter API から指定日の為替レートを取得し、jpyRates を構築する。
// レスポンスは 1JPY あたりの各通貨レートなので、逆数を取って「1通貨 = N JPY」に変換する。
func fetchJPYRates(ctx context.Context, client *http.Client, date string) error {
	if !dateRegex.MatchString(date) {
		return fmt.Errorf("invalid date format: %q (expected YYYY-MM-DD)", date)
	}
	url := fmt.Sprintf("https://api.frankfurter.dev/v1/%s?base=JPY", date)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("exchange rate API request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("exchange rate API returned HTTP %d", resp.StatusCode)
	}

	var result frankfurterResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil {
		return fmt.Errorf("exchange rate API response parse error: %w", err)
	}

	rates := make(map[string]float64, len(result.Rates)+1)
	rates["JPY"] = 1
	for code, rate := range result.Rates {
		if rate > 0 {
			rates[code] = 1 / rate
		}
	}
	setJPYRates(rates)
	return nil
}

func formatAmount(currency string, amount float64) string {
	sym, ok := currencyToSymbol[currency]
	if !ok {
		sym = currency + " "
	}
	decimals := 2
	if def, ok := currencyDefs[currency]; ok && def.ZeroDecimal {
		decimals = 0
	}
	num := formatWithCommas(amount, decimals)
	return sym + num
}
