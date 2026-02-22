package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestPrintRanking(t *testing.T) {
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
	if !strings.Contains(out, "Total: 3 super chats") {
		t.Errorf("expected total count of 3, got:\n%s", out)
	}
	if !strings.Contains(out, "Exchange rates are approximate") {
		t.Errorf("expected exchange rate disclaimer, got:\n%s", out)
	}
}

func TestPrintSummary_Empty(t *testing.T) {
	var buf bytes.Buffer
	printSummary(&buf, []superChat{})
	out := buf.String()

	if !strings.Contains(out, "Total: 0 super chats") {
		t.Errorf("expected total count of 0, got:\n%s", out)
	}
}
