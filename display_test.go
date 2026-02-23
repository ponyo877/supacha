package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestPrintRanking(t *testing.T) {
	t.Parallel()
	rates := NewExchangeRates(map[string]float64{"JPY": 1, "USD": 150})
	superChats := []superChat{
		{Currency: "USD", Amount: 50.00, AuthorName: "Alice", OffsetMsec: 60000},
		{Currency: "JPY", Amount: 1000, AuthorName: "Bob", OffsetMsec: 120000},
	}

	var buf bytes.Buffer
	printRanking(&buf, superChats, rates)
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
	// ヘッダー行のカラムを検証
	if !strings.Contains(out, "#") {
		t.Errorf("expected '#' column header, got:\n%s", out)
	}
	if !strings.Contains(out, "JPY") {
		t.Errorf("expected 'JPY' column header, got:\n%s", out)
	}
	if !strings.Contains(out, "Original") {
		t.Errorf("expected 'Original' column header, got:\n%s", out)
	}
	if !strings.Contains(out, "User") {
		t.Errorf("expected 'User' column header, got:\n%s", out)
	}
	if !strings.Contains(out, "Time") {
		t.Errorf("expected 'Time' column header, got:\n%s", out)
	}
	// 区切り線の存在確認
	if !strings.Contains(out, "─") {
		t.Errorf("expected separator line, got:\n%s", out)
	}
}

func TestPrintRanking_Order(t *testing.T) {
	t.Parallel()
	rates := NewExchangeRates(map[string]float64{"JPY": 1, "USD": 150})
	superChats := []superChat{
		{Currency: "JPY", Amount: 1000, AuthorName: "Bob", OffsetMsec: 120000},
		{Currency: "USD", Amount: 50.00, AuthorName: "Alice", OffsetMsec: 60000},
	}

	var buf bytes.Buffer
	printRanking(&buf, superChats, rates)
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
	// Alice の行には ¥7,500 が含まれるべき
	if !strings.Contains(out, "¥7,500") {
		t.Errorf("expected ¥7,500 for Alice ($50 * 150), got:\n%s", out)
	}
	// Bob の行には ¥1,000 が含まれるべき
	if !strings.Contains(out, "¥1,000") {
		t.Errorf("expected ¥1,000 for Bob, got:\n%s", out)
	}
	// Alice のオリジナル金額 $50.00
	if !strings.Contains(out, "$50.00") {
		t.Errorf("expected $50.00 for Alice, got:\n%s", out)
	}
	// 時間の表示確認
	if !strings.Contains(out, "1:00") {
		t.Errorf("expected 1:00 for Alice (60000ms), got:\n%s", out)
	}
	if !strings.Contains(out, "2:00") {
		t.Errorf("expected 2:00 for Bob (120000ms), got:\n%s", out)
	}
}

func TestPrintRanking_MoreThanDefaultTopN(t *testing.T) {
	t.Parallel()
	rates := NewExchangeRates(map[string]float64{"JPY": 1})
	superChats := make([]superChat, 25)
	for i := range superChats {
		superChats[i] = superChat{Currency: "JPY", Amount: float64(i+1) * 100, AuthorName: "User", OffsetMsec: 0}
	}

	var buf bytes.Buffer
	printRanking(&buf, superChats, rates)
	out := buf.String()

	if !strings.Contains(out, "TOP20") {
		t.Errorf("expected TOP20 for >20 entries, got:\n%s", out)
	}
	// 21番目以降は表示されない
	lines := strings.Split(out, "\n")
	dataLineCount := 0
	for _, line := range lines {
		// 数値ランク行（先頭にスペース+数字）をカウント
		trimmed := strings.TrimSpace(line)
		if len(trimmed) > 0 && trimmed[0] >= '1' && trimmed[0] <= '9' {
			dataLineCount++
		}
	}
	if dataLineCount > 20 {
		t.Errorf("expected at most 20 data lines, got %d", dataLineCount)
	}
}

func TestPrintRanking_SingleEntry(t *testing.T) {
	t.Parallel()
	rates := NewExchangeRates(map[string]float64{"JPY": 1})
	superChats := []superChat{
		{Currency: "JPY", Amount: 500, AuthorName: "Only", OffsetMsec: 0},
	}

	var buf bytes.Buffer
	printRanking(&buf, superChats, rates)
	out := buf.String()

	if !strings.Contains(out, "TOP1") {
		t.Errorf("expected TOP1 for single entry, got:\n%s", out)
	}
	if !strings.Contains(out, "Only") {
		t.Errorf("expected 'Only' in output, got:\n%s", out)
	}
}

func TestPrintRanking_LongAuthorName(t *testing.T) {
	t.Parallel()
	rates := NewExchangeRates(map[string]float64{"JPY": 1})
	superChats := []superChat{
		{Currency: "JPY", Amount: 1000, AuthorName: "VeryLongUserNameThatExceedsColumn", OffsetMsec: 0},
	}

	var buf bytes.Buffer
	printRanking(&buf, superChats, rates)
	out := buf.String()

	// 省略記号が含まれるべき
	if !strings.Contains(out, "…") {
		t.Errorf("expected truncation ellipsis for long name, got:\n%s", out)
	}
}

func TestPrintSummary(t *testing.T) {
	t.Parallel()
	rates := NewExchangeRates(map[string]float64{"JPY": 1, "USD": 150})
	superChats := []superChat{
		{Currency: "USD", Amount: 10.00, AuthorName: "Alice", OffsetMsec: 0},
		{Currency: "USD", Amount: 20.00, AuthorName: "Bob", OffsetMsec: 0},
		{Currency: "JPY", Amount: 1000, AuthorName: "Charlie", OffsetMsec: 0},
	}

	var buf bytes.Buffer
	printSummary(&buf, superChats, rates)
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
	// 各通貨の件数確認
	if !strings.Contains(out, "USD: $30.00 (2)") {
		t.Errorf("expected 'USD: $30.00 (2)', got:\n%s", out)
	}
	if !strings.Contains(out, "JPY: ¥1,000 (1)") {
		t.Errorf("expected 'JPY: ¥1,000 (1)', got:\n%s", out)
	}
	// 区切り線
	if !strings.Contains(out, "---") {
		t.Errorf("expected separator line, got:\n%s", out)
	}
}

func TestPrintSummary_TotalUSDOnly(t *testing.T) {
	t.Parallel()
	rates := NewExchangeRates(map[string]float64{"JPY": 1, "USD": 150})
	superChats := []superChat{
		{Currency: "USD", Amount: 10.00},
		{Currency: "USD", Amount: 20.00},
	}

	var buf bytes.Buffer
	printSummary(&buf, superChats, rates)
	out := buf.String()

	if !strings.Contains(out, "Total: 2 super chats (USD: $30.00)") {
		t.Errorf("expected USD-only total, got:\n%s", out)
	}
	if strings.Contains(out, "approximate") {
		t.Errorf("should not show disclaimer for USD-only, got:\n%s", out)
	}
}

func TestPrintSummary_TotalUSDAndJPY(t *testing.T) {
	t.Parallel()
	rates := NewExchangeRates(map[string]float64{"JPY": 1, "USD": 150})
	superChats := []superChat{
		{Currency: "USD", Amount: 10.00},
		{Currency: "JPY", Amount: 1000},
	}

	var buf bytes.Buffer
	printSummary(&buf, superChats, rates)
	out := buf.String()

	// Total JPY = 10*150 + 1000 = 2500, USD = 2500/150 ≈ 16.67
	if !strings.Contains(out, "Total: 2 super chats") {
		t.Errorf("expected total count of 2, got:\n%s", out)
	}
	if !strings.Contains(out, "USD: $16.67") {
		t.Errorf("expected USD: $16.67 in total, got:\n%s", out)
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
	t.Parallel()
	rates := NewExchangeRates(map[string]float64{"JPY": 1, "USD": 150, "EUR": 160})
	superChats := []superChat{
		{Currency: "USD", Amount: 10.00},
		{Currency: "JPY", Amount: 1000},
		{Currency: "EUR", Amount: 100.00},
	}

	var buf bytes.Buffer
	printSummary(&buf, superChats, rates)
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
	t.Parallel()
	rates := NewExchangeRates(map[string]float64{"JPY": 1})
	superChats := []superChat{
		{Currency: "JPY", Amount: 1000},
	}

	var buf bytes.Buffer
	printSummary(&buf, superChats, rates)
	out := buf.String()

	// USD レートがなくても JPY 合計は表示する
	if !strings.Contains(out, "Total: 1 super chat (JPY: ¥1,000)") {
		t.Errorf("expected JPY fallback total, got:\n%s", out)
	}
}

func TestPrintSummary_Empty(t *testing.T) {
	t.Parallel()
	rates := NewExchangeRates(map[string]float64{"JPY": 1, "USD": 150})

	var buf bytes.Buffer
	printSummary(&buf, []superChat{}, rates)
	out := buf.String()

	if !strings.Contains(out, "Summary by Currency") {
		t.Errorf("expected summary header even for empty input, got:\n%s", out)
	}
	if strings.Contains(out, "Total:") {
		t.Errorf("should not show total for empty input, got:\n%s", out)
	}
}

func TestPrintSummary_UnconvertedCurrencies(t *testing.T) {
	t.Parallel()
	rates := NewExchangeRates(map[string]float64{"JPY": 1, "USD": 150})
	superChats := []superChat{
		{Currency: "USD", Amount: 10.00},
		{Currency: "XYZ", Amount: 50.00},
		{Currency: "XYZ", Amount: 30.00},
	}

	var buf bytes.Buffer
	printSummary(&buf, superChats, rates)
	out := buf.String()

	if !strings.Contains(out, "2 chats excluded from total (unknown currency)") {
		t.Errorf("expected unconverted currency warning, got:\n%s", out)
	}
}

func TestPrintSummary_CurrencySortedAlphabetically(t *testing.T) {
	t.Parallel()
	rates := NewExchangeRates(map[string]float64{"JPY": 1, "USD": 150, "EUR": 160, "GBP": 190})
	superChats := []superChat{
		{Currency: "GBP", Amount: 10},
		{Currency: "EUR", Amount: 20},
		{Currency: "USD", Amount: 30},
		{Currency: "JPY", Amount: 1000},
	}

	var buf bytes.Buffer
	printSummary(&buf, superChats, rates)
	out := buf.String()

	// 通貨はアルファベット順で表示されるべき
	eurIdx := strings.Index(out, "EUR:")
	gbpIdx := strings.Index(out, "GBP:")
	jpyIdx := strings.Index(out, "JPY:")
	usdIdx := strings.Index(out, "USD:")

	if eurIdx == -1 || gbpIdx == -1 || jpyIdx == -1 || usdIdx == -1 {
		t.Fatalf("expected all currencies in output, got:\n%s", out)
	}
	if !(eurIdx < gbpIdx && gbpIdx < jpyIdx && jpyIdx < usdIdx) {
		t.Errorf("expected alphabetical order EUR < GBP < JPY < USD, got EUR=%d GBP=%d JPY=%d USD=%d\n%s",
			eurIdx, gbpIdx, jpyIdx, usdIdx, out)
	}
}

func TestPrintSummary_UnknownCurrencyNotSecond(t *testing.T) {
	t.Parallel()
	// XYZ は為替レート不明(jpyVal=0)なので second currency に選出されてはいけない
	rates := NewExchangeRates(map[string]float64{"JPY": 1, "USD": 150})
	superChats := []superChat{
		{Currency: "USD", Amount: 10.00},
		{Currency: "XYZ", Amount: 9999.00}, // 大量だが JPY 換算は 0
	}

	var buf bytes.Buffer
	printSummary(&buf, superChats, rates)
	out := buf.String()

	// XYZ が second currency として Total 行に表示されてはいけない
	if strings.Contains(out, "XYZ:") && strings.Contains(out, "Total:") {
		// Total 行に XYZ が含まれていないことを確認
		for _, line := range strings.Split(out, "\n") {
			if strings.Contains(line, "Total:") && strings.Contains(line, "XYZ:") {
				t.Errorf("XYZ (unknown rate) should not appear as second currency in Total line, got:\n%s", out)
			}
		}
	}

	// USD のみの Total 行になるべき
	if !strings.Contains(out, "Total: 2 super chats (USD:") {
		t.Errorf("expected USD-only total line, got:\n%s", out)
	}
}

func TestSuperChatNoun(t *testing.T) {
	t.Parallel()
	if got := superChatNoun(0); got != "super chats" {
		t.Errorf("superChatNoun(0) = %q, want %q", got, "super chats")
	}
	if got := superChatNoun(1); got != "super chat" {
		t.Errorf("superChatNoun(1) = %q, want %q", got, "super chat")
	}
	if got := superChatNoun(2); got != "super chats" {
		t.Errorf("superChatNoun(2) = %q, want %q", got, "super chats")
	}
	if got := superChatNoun(100); got != "super chats" {
		t.Errorf("superChatNoun(100) = %q, want %q", got, "super chats")
	}
}
