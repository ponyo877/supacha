package main

import (
	"bytes"
	"math"
	"strings"
	"testing"
)

func TestParseAmount(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		input   string
		wantCur string
		wantAmt float64
		wantErr bool
	}{
		{"USD basic", "$5.00", "USD", 5.00, false},
		{"JPY basic", "¥1,000", "JPY", 1000, false},
		{"JPY no comma", "¥500", "JPY", 500, false},
		{"EUR", "€10.50", "EUR", 10.50, false},
		{"GBP", "£25.00", "GBP", 25.00, false},
		{"CAD", "CA$100.00", "CAD", 100.00, false},
		{"AUD", "A$50.00", "AUD", 50.00, false},
		{"HKD", "HK$200.00", "HKD", 200.00, false},
		{"TWD", "NT$30.00", "TWD", 30.00, false},
		{"KRW", "₩10,000", "KRW", 10000, false},
		{"large amount", "$1,234,567.89", "USD", 1234567.89, false},
		{"with space", "$ 10.00", "USD", 10.00, false},
		{"unknown symbol", "CHF 50.00", "CHF", 50.00, false},
		{"suffix EUR", "10.50 €", "EUR", 10.50, false},
		{"suffix currency code", "50.00 CHF", "CHF", 50.00, false},
		{"suffix no space", "100€", "EUR", 100, false},
		{"empty string", "", "", 0, true},
		{"no symbol", "100", "", 0, true},
		{"only symbol", "$", "", 0, true},
		{"zero amount", "$0", "", 0, true},
		{"negative amount", "-$10.00", "", 0, true},
		{"very large amount", "$999999999999", "USD", 999999999999, false},
		{"extra decimals", "$1.234", "USD", 1.234, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cur, amt, err := parseAmount(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseAmount(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if cur != tt.wantCur {
				t.Errorf("parseAmount(%q) currency = %q, want %q", tt.input, cur, tt.wantCur)
			}
			if math.Abs(amt-tt.wantAmt) > 0.001 {
				t.Errorf("parseAmount(%q) amount = %f, want %f", tt.input, amt, tt.wantAmt)
			}
		})
	}
}

func TestToJPY(t *testing.T) {
	t.Parallel()
	rates := NewExchangeRates(map[string]float64{
		"JPY": 1,
		"USD": 150,
		"EUR": 163,
		"KRW": 0.11,
	})

	tests := []struct {
		name    string
		sc      superChat
		wantJPY float64
	}{
		{"JPY passthrough", superChat{Currency: "JPY", Amount: 1000}, 1000},
		{"USD conversion", superChat{Currency: "USD", Amount: 10}, 1500},
		{"EUR conversion", superChat{Currency: "EUR", Amount: 10}, 1630},
		{"KRW conversion", superChat{Currency: "KRW", Amount: 10000}, 1100},
		{"unknown currency returns zero", superChat{Currency: "XYZ", Amount: 100}, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := tt.sc.toJPY(rates)
			if math.Abs(got-tt.wantJPY) > 0.01 {
				t.Errorf("toJPY() = %f, want %f", got, tt.wantJPY)
			}
		})
	}
}

func TestWarnUnknownCurrencies(t *testing.T) {
	t.Parallel()
	rates := NewExchangeRates(map[string]float64{"JPY": 1, "USD": 150})
	superChats := []superChat{
		{Currency: "USD", Amount: 10},
		{Currency: "XYZ", Amount: 5},
		{Currency: "XYZ", Amount: 10},
		{Currency: "ABC", Amount: 1},
	}

	var buf bytes.Buffer
	warnUnknownCurrencies(&buf, superChats, rates)
	out := buf.String()

	if !strings.Contains(out, `"XYZ"`) {
		t.Errorf("expected warning for XYZ, got:\n%s", out)
	}
	if !strings.Contains(out, `"ABC"`) {
		t.Errorf("expected warning for ABC, got:\n%s", out)
	}
	if strings.Contains(out, `"USD"`) {
		t.Errorf("should not warn for known currency USD, got:\n%s", out)
	}
}

func TestWarnUnknownCurrencies_AllKnown(t *testing.T) {
	t.Parallel()
	rates := NewExchangeRates(map[string]float64{"JPY": 1, "USD": 150})
	superChats := []superChat{
		{Currency: "USD", Amount: 10},
		{Currency: "JPY", Amount: 500},
	}

	var buf bytes.Buffer
	warnUnknownCurrencies(&buf, superChats, rates)
	if buf.Len() != 0 {
		t.Errorf("expected no warnings for known currencies, got: %q", buf.String())
	}
}
