package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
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

// ExchangeRates は為替レート(1通貨 = N JPY)を保持する値オブジェクト。
// グローバル状態を持たず、生成後は不変として扱う。
type ExchangeRates struct {
	rates map[string]float64
}

// NewExchangeRates は指定されたレートマップから ExchangeRates を生成する。
// 呼び出し元のマップ変更による影響を防ぐため、防御的コピーを行う。
func NewExchangeRates(rates map[string]float64) *ExchangeRates {
	copied := make(map[string]float64, len(rates))
	for k, v := range rates {
		copied[k] = v
	}
	return &ExchangeRates{rates: copied}
}

// DefaultExchangeRates は JPY=1 のみを持つデフォルトレートを返す。
func DefaultExchangeRates() *ExchangeRates {
	return NewExchangeRates(map[string]float64{"JPY": 1})
}

// GetJPYRate は指定通貨の JPY レートを返す。未登録の場合は 0, false を返す。
func (er *ExchangeRates) GetJPYRate(currency string) (float64, bool) {
	rate, ok := er.rates[currency]
	return rate, ok
}

func init() {
	symbolToCurrency = make(map[string]string, len(currencyDefs))
	currencyToSymbol = make(map[string]string, len(currencyDefs))
	for code, def := range currencyDefs {
		if existing, ok := symbolToCurrency[def.Symbol]; ok {
			panic(fmt.Sprintf("duplicate currency symbol %q: used by both %s and %s", def.Symbol, existing, code))
		}
		symbolToCurrency[def.Symbol] = code
		currencyToSymbol[code] = def.Symbol
	}
}

type frankfurterResponse struct {
	Rates map[string]float64 `json:"rates"`
}

var dateRegex = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// maxExchangeRateResponseSize は為替レート API レスポンスの最大サイズ。
const maxExchangeRateResponseSize = 1 << 20 // 1MB

// fetchJPYRates は Frankfurter API から指定日の為替レートを取得し、ExchangeRates を返す。
// レスポンスは 1JPY あたりの各通貨レートなので、逆数を取って「1通貨 = N JPY」に変換する。
func fetchJPYRates(ctx context.Context, client *http.Client, date string) (*ExchangeRates, error) {
	if !dateRegex.MatchString(date) {
		return nil, fmt.Errorf("invalid date format: %q (expected YYYY-MM-DD)", date)
	}
	url := fmt.Sprintf("https://api.frankfurter.dev/v1/%s?base=JPY", date)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("exchange rate API request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("exchange rate API returned HTTP %d", resp.StatusCode)
	}

	var result frankfurterResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxExchangeRateResponseSize)).Decode(&result); err != nil {
		return nil, fmt.Errorf("exchange rate API response parse error: %w", err)
	}

	rates := make(map[string]float64, len(result.Rates)+1)
	rates["JPY"] = 1
	for code, rate := range result.Rates {
		// rate == 0 は API の異常値として除外する。
		// ゼロ除算を防ぎ、JPY レートの逆数計算を安全に行う。
		if rate > 0 {
			rates[code] = 1 / rate
		}
	}
	return NewExchangeRates(rates), nil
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
