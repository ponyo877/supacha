package main

type currencyDef struct {
	Symbol      string
	JPYRate     float64
	ZeroDecimal bool
}

// currencyDefs は概算の為替レート定義。正確なレートではなく、おおよその目安として使用する。
var currencyDefs = map[string]currencyDef{
	"USD": {"$", 150, false},
	"EUR": {"€", 163, false},
	"JPY": {"¥", 1, true}, // ¥ は CNY(中国元) でも使用されるが、YouTube Super Chat では JPY として扱う
	"GBP": {"£", 190, false},
	"INR": {"₹", 1.8, false},
	"KRW": {"₩", 0.11, true},
	"CAD": {"CA$", 108, false},
	"AUD": {"A$", 97, false},
	"HKD": {"HK$", 19, false},
	"TWD": {"NT$", 4.6, false},
	"BRL": {"R$", 26, false},
	"MXN": {"MX$", 7.4, false},
	"NZD": {"NZ$", 89, false},
	"PHP": {"₱", 2.6, false},
	"ILS": {"₪", 41, false},
	"THB": {"฿", 4.3, false},
}

// 以下のマップは init() で一度だけ初期化され、以降は読み取り専用として扱う。
var (
	symbolToCurrency map[string]string
	currencyToSymbol map[string]string
	jpyRates         map[string]float64
)

func init() {
	symbolToCurrency = make(map[string]string, len(currencyDefs))
	currencyToSymbol = make(map[string]string, len(currencyDefs))
	jpyRates = make(map[string]float64, len(currencyDefs))
	for code, def := range currencyDefs {
		symbolToCurrency[def.Symbol] = code
		currencyToSymbol[code] = def.Symbol
		jpyRates[code] = def.JPYRate
	}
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
