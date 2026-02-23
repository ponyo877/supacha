package main

import (
	"bytes"
	"strings"
	"testing"
)

func setJPYRates(t *testing.T, rates map[string]float64) {
	t.Helper()
	old := jpyRates
	jpyRates = rates
	t.Cleanup(func() { jpyRates = old })
}

func TestPrintRanking(t *testing.T) {
	setJPYRates(t, map[string]float64{"JPY": 1, "USD": 150})
	superChats := []superChat{
		{Currency: "USD", Amount: 50.00, AuthorName: "Alice", OffsetMsec: 60000},
		{Currency: "JPY", Amount: 1000, AuthorName: "Bob", OffsetMsec: 120000},
	}

	var buf bytes.Buffer
	printRanking(&buf, superChats)
	out := buf.String()

	if !strings.Contains(out, "TOP2") {
		t.Errorf("expected dynamic TOP count, got:\n%s", out)
	}
	if !strings.Contains(out, "Alice") {
		t.Errorf("expected Alice in output, got:\n%s", out)
	}
	if !strings.Contains(out, "Bob") {
		t.Errorf("expected Bob in output, got:\n%s", out)
	}
	if !strings.Contains(out, "¥") {
		t.Errorf("expected yen sign in output, got:\n%s", out)
	}
}

func TestPrintRanking_Order(t *testing.T) {
	setJPYRates(t, map[string]float64{"JPY": 1, "USD": 150})
	superChats := []superChat{
		{Currency: "JPY", Amount: 1000, AuthorName: "Bob", OffsetMsec: 120000},
		{Currency: "USD", Amount: 50.00, AuthorName: "Alice", OffsetMsec: 60000},
	}

	var buf bytes.Buffer
	printRanking(&buf, superChats)
	out := buf.String()

	// Alice ($50 = ¥7,500) should rank above Bob (¥1,000)
	aliceIdx := strings.Index(out, "Alice")
	bobIdx := strings.Index(out, "Bob")
	if aliceIdx == -1 || bobIdx == -1 {
		t.Fatalf("expected both Alice and Bob in output, got:\n%s", out)
	}
	if aliceIdx > bobIdx {
		t.Errorf("expected Alice (¥7,500) before Bob (¥1,000) in ranking, got:\n%s", out)
	}
}

func TestPrintRanking_MoreThanDefaultTopN(t *testing.T) {
	setJPYRates(t, map[string]float64{"JPY": 1})
	superChats := make([]superChat, 25)
	for i := range superChats {
		superChats[i] = superChat{Currency: "JPY", Amount: float64(i+1) * 100, AuthorName: "User", OffsetMsec: 0}
	}

	var buf bytes.Buffer
	printRanking(&buf, superChats)
	out := buf.String()

	if !strings.Contains(out, "TOP20") {
		t.Errorf("expected TOP20 for >20 entries, got:\n%s", out)
	}
}

func TestPrintSummary(t *testing.T) {
	setJPYRates(t, map[string]float64{"JPY": 1, "USD": 150})
	superChats := []superChat{
		{Currency: "USD", Amount: 10.00, AuthorName: "Alice", OffsetMsec: 0},
		{Currency: "USD", Amount: 20.00, AuthorName: "Bob", OffsetMsec: 0},
		{Currency: "JPY", Amount: 1000, AuthorName: "Charlie", OffsetMsec: 0},
	}

	var buf bytes.Buffer
	printSummary(&buf, superChats)
	out := buf.String()

	if !strings.Contains(out, "Summary by Currency") {
		t.Errorf("expected summary header, got:\n%s", out)
	}
	if !strings.Contains(out, "USD") {
		t.Errorf("expected USD in summary, got:\n%s", out)
	}
	if !strings.Contains(out, "JPY") {
		t.Errorf("expected JPY in summary, got:\n%s", out)
	}
}

func TestPrintSummary_TotalUSDOnly(t *testing.T) {
	setJPYRates(t, map[string]float64{"JPY": 1, "USD": 150})
	superChats := []superChat{
		{Currency: "USD", Amount: 10.00},
		{Currency: "USD", Amount: 20.00},
	}

	var buf bytes.Buffer
	printSummary(&buf, superChats)
	out := buf.String()

	if !strings.Contains(out, "Total: 2 super chats (USD: $30.00)") {
		t.Errorf("expected USD-only total, got:\n%s", out)
	}
	if strings.Contains(out, "approximate") {
		t.Errorf("should not show disclaimer for USD-only, got:\n%s", out)
	}
}

func TestPrintSummary_TotalUSDAndJPY(t *testing.T) {
	setJPYRates(t, map[string]float64{"JPY": 1, "USD": 150})
	superChats := []superChat{
		{Currency: "USD", Amount: 10.00},
		{Currency: "JPY", Amount: 1000},
	}

	var buf bytes.Buffer
	printSummary(&buf, superChats)
	out := buf.String()

	// Total JPY = 10*150 + 1000 = 2500, USD = 2500/150 = 16.67
	if !strings.Contains(out, "Total: 2 super chats") {
		t.Errorf("expected total count of 2, got:\n%s", out)
	}
	// JPY should be the second currency (largest non-USD by JPY value)
	if !strings.Contains(out, "JPY:") {
		t.Errorf("expected JPY in total line, got:\n%s", out)
	}
	if !strings.Contains(out, "approximate") {
		t.Errorf("expected disclaimer for USD+JPY mix, got:\n%s", out)
	}
}

func TestPrintSummary_TotalWithEUR(t *testing.T) {
	setJPYRates(t, map[string]float64{"JPY": 1, "USD": 150, "EUR": 160})
	superChats := []superChat{
		{Currency: "USD", Amount: 10.00},
		{Currency: "JPY", Amount: 1000},
		{Currency: "EUR", Amount: 100.00},
	}

	var buf bytes.Buffer
	printSummary(&buf, superChats)
	out := buf.String()

	// EUR: 100*160=16000 JPY, JPY: 1000 JPY → EUR is largest non-USD
	if !strings.Contains(out, "Total: 3 super chats") {
		t.Errorf("expected total count of 3, got:\n%s", out)
	}
	if !strings.Contains(out, "EUR:") {
		t.Errorf("expected EUR as second currency (largest non-USD), got:\n%s", out)
	}
	if !strings.Contains(out, "approximate") {
		t.Errorf("expected disclaimer, got:\n%s", out)
	}
}

func TestPrintSummary_TotalNoUSDRate(t *testing.T) {
	setJPYRates(t, map[string]float64{"JPY": 1})
	superChats := []superChat{
		{Currency: "JPY", Amount: 1000},
	}

	var buf bytes.Buffer
	printSummary(&buf, superChats)
	out := buf.String()

	if strings.Contains(out, "Total:") {
		t.Errorf("should not show total when USD rate is unavailable, got:\n%s", out)
	}
}

func TestPrintSummary_Empty(t *testing.T) {
	setJPYRates(t, map[string]float64{"JPY": 1, "USD": 150})

	var buf bytes.Buffer
	printSummary(&buf, []superChat{})
	out := buf.String()

	if !strings.Contains(out, "Summary by Currency") {
		t.Errorf("expected summary header even for empty input, got:\n%s", out)
	}
	if strings.Contains(out, "Total:") {
		t.Errorf("should not show total for empty input, got:\n%s", out)
	}
}

func TestPrintSummary_UnconvertedCurrencies(t *testing.T) {
	setJPYRates(t, map[string]float64{"JPY": 1, "USD": 150})
	superChats := []superChat{
		{Currency: "USD", Amount: 10.00},
		{Currency: "XYZ", Amount: 50.00},
		{Currency: "XYZ", Amount: 30.00},
	}

	var buf bytes.Buffer
	printSummary(&buf, superChats)
	out := buf.String()

	if !strings.Contains(out, "2 chats excluded from total (unknown currency)") {
		t.Errorf("expected unconverted currency warning, got:\n%s", out)
	}
}
