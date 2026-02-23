package main

import (
	"math"
	"testing"
)

func TestFormatWithCommas(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		n        float64
		decimals int
		want     string
	}{
		{"zero", 0, 0, "0"},
		{"small", 5, 2, "5.00"},
		{"hundreds", 999, 0, "999"},
		{"thousands", 1000, 0, "1,000"},
		{"large", 1234567, 0, "1,234,567"},
		{"with decimals", 1234567.89, 2, "1,234,567.89"},
		{"negative small", -5, 2, "-5.00"},
		{"negative thousands", -1000, 0, "-1,000"},
		{"negative large", -1234567.89, 2, "-1,234,567.89"},
		{"fractional only", 0.99, 2, "0.99"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := formatWithCommas(tt.n, tt.decimals)
			if got != tt.want {
				t.Errorf("formatWithCommas(%f, %d) = %q, want %q", tt.n, tt.decimals, got, tt.want)
			}
		})
	}
}

func TestFormatOffset(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		msec int64
		want string
	}{
		{"zero", 0, "0:00"},
		{"one minute", 60000, "1:00"},
		{"mixed", 90500, "1:30"},
		{"large", 3661000, "61:01"},
		{"negative", -90000, "-1:30"},
		{"24 hours", 86400000, "1440:00"},
		{"over 24 hours", 90061000, "1501:01"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := formatOffset(tt.msec)
			if got != tt.want {
				t.Errorf("formatOffset(%d) = %q, want %q", tt.msec, got, tt.want)
			}
		})
	}
}

func TestFormatOffset_MinInt64NoPanic(t *testing.T) {
	t.Parallel()
	// math.MinInt64 でパニックしないことを確認
	got := formatOffset(math.MinInt64)
	if got == "" {
		t.Error("formatOffset(math.MinInt64) returned empty string")
	}
	if got[0] != '-' {
		t.Errorf("formatOffset(math.MinInt64) should start with '-', got %q", got)
	}
}

func TestDisplayWidth(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		input string
		want  int
	}{
		{"ascii", "hello", 5},
		{"CJK", "日本語", 6},
		{"mixed", "ab日本", 6},
		{"empty", "", 0},
		{"symbols", "$100", 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := displayWidth(tt.input)
			if got != tt.want {
				t.Errorf("displayWidth(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}

func TestTruncateToWidth(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		input string
		width int
		want  string
	}{
		{"no truncation", "hello", 10, "hello"},
		{"exact fit", "hello", 5, "hello"},
		{"truncate ascii", "hello world", 8, "hello w…"},
		{"truncate CJK", "日本語テスト", 7, "日本語…"},
		{"short width", "abcdef", 4, "abc…"},
		{"width 1", "abc", 1, "…"},
		{"width 0", "abc", 0, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := truncateToWidth(tt.input, tt.width)
			if got != tt.want {
				t.Errorf("truncateToWidth(%q, %d) = %q, want %q", tt.input, tt.width, got, tt.want)
			}
		})
	}
}

func TestPadRight(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		input string
		width int
		want  string
	}{
		{"shorter than width", "hi", 5, "hi   "},
		{"exact width", "hello", 5, "hello"},
		{"longer than width", "hello world", 5, "hello world"},
		{"empty string", "", 3, "   "},
		{"CJK shorter", "日本", 6, "日本  "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := padRight(tt.input, tt.width)
			if got != tt.want {
				t.Errorf("padRight(%q, %d) = %q, want %q", tt.input, tt.width, got, tt.want)
			}
		})
	}
}

func TestPadLeft(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		input string
		width int
		want  string
	}{
		{"shorter than width", "hi", 5, "   hi"},
		{"exact width", "hello", 5, "hello"},
		{"longer than width", "hello world", 5, "hello world"},
		{"empty string", "", 3, "   "},
		{"CJK shorter", "日本", 6, "  日本"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := padLeft(tt.input, tt.width)
			if got != tt.want {
				t.Errorf("padLeft(%q, %d) = %q, want %q", tt.input, tt.width, got, tt.want)
			}
		})
	}
}

func TestIsWide(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		r    rune
		want bool
	}{
		{"ASCII letter", 'A', false},
		{"ASCII digit", '0', false},
		{"CJK ideograph", '日', true},
		{"hiragana", 'あ', true},
		{"katakana", 'ア', true},
		{"hangul", '한', true},
		{"dollar sign", '$', false},
		{"yen sign", '¥', false},
		{"fullwidth exclamation", '！', true},
		{"emoji smile", '😀', true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := isWide(tt.r)
			if got != tt.want {
				t.Errorf("isWide(%q) = %v, want %v", tt.r, got, tt.want)
			}
		})
	}
}
