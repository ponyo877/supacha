package main

import "testing"

func TestCurrencyDefsConsistency(t *testing.T) {
	for code, def := range currencyDefs {
		if sym, ok := currencyToSymbol[code]; !ok {
			t.Errorf("currencyToSymbol missing code %q", code)
		} else if sym != def.Symbol {
			t.Errorf("currencyToSymbol[%q] = %q, want %q", code, sym, def.Symbol)
		}

		if got, ok := symbolToCurrency[def.Symbol]; !ok {
			t.Errorf("symbolToCurrency missing symbol %q", def.Symbol)
		} else if got != code {
			t.Errorf("symbolToCurrency[%q] = %q, want %q", def.Symbol, got, code)
		}

		if rate, ok := jpyRates[code]; !ok {
			t.Errorf("jpyRates missing code %q", code)
		} else if rate != def.JPYRate {
			t.Errorf("jpyRates[%q] = %f, want %f", code, rate, def.JPYRate)
		}
	}

	if len(symbolToCurrency) != len(currencyDefs) {
		t.Errorf("symbolToCurrency has %d entries, currencyDefs has %d", len(symbolToCurrency), len(currencyDefs))
	}
	if len(currencyToSymbol) != len(currencyDefs) {
		t.Errorf("currencyToSymbol has %d entries, currencyDefs has %d", len(currencyToSymbol), len(currencyDefs))
	}
	if len(jpyRates) != len(currencyDefs) {
		t.Errorf("jpyRates has %d entries, currencyDefs has %d", len(jpyRates), len(currencyDefs))
	}
}

func TestFormatAmount(t *testing.T) {
	tests := []struct {
		name     string
		currency string
		amount   float64
		want     string
	}{
		{"JPY zero decimals", "JPY", 1000, "¥1,000"},
		{"KRW zero decimals", "KRW", 5000, "₩5,000"},
		{"USD two decimals", "USD", 5.00, "$5.00"},
		{"EUR two decimals", "EUR", 123.45, "€123.45"},
		{"CAD multi-char symbol", "CAD", 100, "CA$100.00"},
		{"unknown currency", "XYZ", 50, "XYZ 50.00"},
		{"large JPY", "JPY", 1234567, "¥1,234,567"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatAmount(tt.currency, tt.amount)
			if got != tt.want {
				t.Errorf("formatAmount(%q, %f) = %q, want %q", tt.currency, tt.amount, got, tt.want)
			}
		})
	}
}
