package server

import (
	"testing"
	"time"

	"github.com/JasonHonKL/Myrida/internal/api"
)

func TestNormalizeNewsSymbols(t *testing.T) {
	got := normalizeNewsSymbols(" nvda, SPY, nvda,, gld ")
	want := []string{"NVDA", "SPY", "GLD"}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d (%v)", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("symbols[%d] = %q, want %q", i, got[i], want[i])
		}
	}

	empty := normalizeNewsSymbols("   ")
	if len(empty) == 0 {
		t.Fatal("expected default symbols for empty input")
	}
}

func TestCleanNewsText(t *testing.T) {
	raw := "<p>Nvidia&nbsp;stock&nbsp;pops</p><script>x</script>"
	got := cleanNewsText(raw)
	want := "Nvidia stock pops x"
	if got != want {
		t.Fatalf("cleanNewsText = %q, want %q", got, want)
	}
}

func TestTrimSourceSuffix(t *testing.T) {
	cases := []struct{ title, source, want string }{
		{"Nvidia stock pops - Yahoo Finance", "Yahoo Finance", "Nvidia stock pops"},
		{"Fed decision | CNBC", "CNBC", "Fed decision"},
		{"Nvidia stock pops", "Yahoo Finance", "Nvidia stock pops"},
	}
	for _, tc := range cases {
		if got := trimSourceSuffix(tc.title, tc.source); got != tc.want {
			t.Fatalf("trimSourceSuffix(%q, %q) = %q, want %q", tc.title, tc.source, got, tc.want)
		}
	}
}

func TestLowValueNews(t *testing.T) {
	junk := []string{
		"WM 8-K/A & SEC Filings",
		"AAPL Dec 2026 315.000 put (AAPL261214P00315000) Stock Price, News, Quote & History",
		"Lightspeed Commerce Inc. (LSPD) Laps the Stock Market: Here's Why",
		"Stock Splits Calendar for:",
	}
	for _, title := range junk {
		if !lowValueNews(title, "Yahoo Finance") {
			t.Fatalf("expected %q to be filtered", title)
		}
	}
	if lowValueNews("Nvidia stock pops as chip sector attempts to rebound", "Yahoo Finance") {
		t.Fatal("real headline was filtered")
	}
	if !lowValueNews("Microsoft Director Smith Gets a 4-Unit Stock Grant", "StockTitan") {
		t.Fatal("expected StockTitan item to be filtered")
	}
}

func TestParseNewsDate(t *testing.T) {
	got := parseNewsDate("Fri, 12 Dec 2026 03:00:00 GMT")
	want := time.Date(2026, time.December, 12, 3, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("parseNewsDate = %v, want %v", got, want)
	}
}

func TestDedupeNews(t *testing.T) {
	items := []api.NewsItem{
		{ID: "1", Title: "Nvidia stock pops"},
		{ID: "2", Title: "NVIDIA  STOCK   POPS"},
		{ID: "3", Title: "Fed decision"},
	}
	got := dedupeNews(items)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
}

func TestShortCompanyName(t *testing.T) {
	cases := map[string]string{
		"NVIDIA Corporation":              "NVIDIA",
		"Apple Inc.":                      "Apple",
		"SPDR S&P 500 ETF Trust":          "SPDR S&P 500",
		"Vanguard Total Stock Market ETF": "Vanguard Total Stock Market",
	}
	for name, want := range cases {
		if got := shortCompanyName(name); got != want {
			t.Fatalf("shortCompanyName(%q) = %q, want %q", name, got, want)
		}
	}
}
