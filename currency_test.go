package main

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCurrencyDefsConsistency(t *testing.T) {
	t.Parallel()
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
	}

	if len(symbolToCurrency) != len(currencyDefs) {
		t.Errorf("symbolToCurrency has %d entries, currencyDefs has %d", len(symbolToCurrency), len(currencyDefs))
	}
	if len(currencyToSymbol) != len(currencyDefs) {
		t.Errorf("currencyToSymbol has %d entries, currencyDefs has %d", len(currencyToSymbol), len(currencyDefs))
	}

	// 各シンボルが一意であることを明示的に検証する
	seen := make(map[string]string, len(currencyDefs))
	for code, def := range currencyDefs {
		if existing, ok := seen[def.Symbol]; ok {
			t.Errorf("duplicate symbol %q: used by both %s and %s", def.Symbol, existing, code)
		}
		seen[def.Symbol] = code
	}
}

func TestFormatAmount(t *testing.T) {
	t.Parallel()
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
			t.Parallel()
			got := formatAmount(tt.currency, tt.amount)
			if got != tt.want {
				t.Errorf("formatAmount(%q, %f) = %q, want %q", tt.currency, tt.amount, got, tt.want)
			}
		})
	}
}

func TestNewExchangeRates_DefensiveCopy(t *testing.T) {
	t.Parallel()
	original := map[string]float64{"JPY": 1, "USD": 150}
	rates := NewExchangeRates(original)

	// 元のマップを変更しても ExchangeRates に影響しないことを確認
	original["USD"] = 999
	original["EUR"] = 160

	gotUSD, ok := rates.GetJPYRate("USD")
	if !ok || gotUSD != 150 {
		t.Errorf("GetJPYRate(USD) = %f, %v; want 150, true (original map mutation should not affect ExchangeRates)", gotUSD, ok)
	}

	_, ok = rates.GetJPYRate("EUR")
	if ok {
		t.Error("GetJPYRate(EUR) should return false (EUR was added after construction)")
	}
}

func TestFetchJPYRates(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"amount":1.0,"base":"JPY","date":"2024-01-15","rates":{"USD":0.00685,"EUR":0.00626,"KRW":9.0621}}`))
	}))
	defer server.Close()

	// fetchJPYRates はURLをハードコードしているので、transportでリダイレクト
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme = "http"
		req.URL.Host = server.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(req)
	})
	client := &http.Client{Transport: transport}

	rates, err := fetchJPYRates(context.Background(), client, "2024-01-15")
	if err != nil {
		t.Fatalf("fetchJPYRates() error = %v", err)
	}

	// JPY should always be 1
	gotJPY, _ := rates.GetJPYRate("JPY")
	if gotJPY != 1 {
		t.Errorf("GetJPYRate(JPY) = %f, want 1", gotJPY)
	}

	// USD: 1/0.00685 ≈ 145.99
	wantUSD := 1.0 / 0.00685
	gotUSD, _ := rates.GetJPYRate("USD")
	if math.Abs(gotUSD-wantUSD) > 0.01 {
		t.Errorf("GetJPYRate(USD) = %f, want ≈%f", gotUSD, wantUSD)
	}

	// KRW: 1/9.0621 ≈ 0.1103
	wantKRW := 1.0 / 9.0621
	gotKRW, _ := rates.GetJPYRate("KRW")
	if math.Abs(gotKRW-wantKRW) > 0.001 {
		t.Errorf("GetJPYRate(KRW) = %f, want ≈%f", gotKRW, wantKRW)
	}
}
