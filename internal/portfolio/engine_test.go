package portfolio

import (
	"testing"
	"time"

	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/shopspring/decimal"
)

func TestComputeSummaryAndHybridHistory(t *testing.T) {
	accounts := []domain.Account{
		{ID: 1, Name: "Chase USD", Type: domain.AccountBank, Currency: "USD", CashBalance: decimal.RequireFromString("10000")},
		{ID: 2, Name: "HSBC HKD", Type: domain.AccountBank, Currency: "HKD", CashBalance: decimal.RequireFromString("78000")}, // ~$10,000 @ 0.1282
		{ID: 3, Name: "IBKR", Type: domain.AccountBroker, Currency: "USD", CashBalance: decimal.RequireFromString("5000")},
		{ID: 4, Name: "Fidelity", Type: domain.AccountBroker, Currency: "USD", CashBalance: decimal.Zero},
	}

	c100 := decimal.RequireFromString("100")
	c160 := decimal.RequireFromString("160")
	holdings := []domain.Holding{
		{ID: 10, AccountID: 3, Symbol: "NVDA", Shares: decimal.RequireFromString("20"), AvgCost: &c100},
		{ID: 11, AccountID: 3, Symbol: "VOO", Shares: decimal.RequireFromString("1.5"), AvgCost: nil}, // optional cost omitted
		{ID: 12, AccountID: 4, Symbol: "NVDA", Shares: decimal.RequireFromString("10"), AvgCost: &c160},
	}

	quotes := map[string]domain.Quote{
		"HKDUSD=X": {Symbol: "HKDUSD=X", Price: decimal.RequireFromString("0.1282051282"), PrevClose: decimal.RequireFromString("0.1282051282"), Currency: "USD"},
		"NVDA":     {Symbol: "NVDA", Price: decimal.RequireFromString("150"), PrevClose: decimal.RequireFromString("140"), Currency: "USD", Name: "NVIDIA"},
		"VOO":      {Symbol: "VOO", Price: decimal.RequireFromString("500"), PrevClose: decimal.RequireFromString("490"), Currency: "USD", Name: "Vanguard S&P 500"},
	}

	// 1. Global aggregated summary.
	sum := ComputeSummary("USD", 0, accounts, holdings, quotes)

	// Cash = 10000 + (78000 * 0.1282051282 = ~10000) + 5000 = 25000
	if !sum.TotalCash.Round(0).Equal(decimal.RequireFromString("25000")) {
		t.Fatalf("expected ~25000 total cash, got %s", sum.TotalCash)
	}
	// Invested = 30*150 (4500) + 1.5*500 (750) = 5250
	if !sum.TotalInvested.Equal(decimal.RequireFromString("5250")) {
		t.Fatalf("expected 5250 total invested, got %s", sum.TotalInvested)
	}
	if len(sum.Holdings) != 2 {
		t.Fatalf("expected 2 aggregated holding rows, got %d", len(sum.Holdings))
	}

	// Top holding is NVDA: 30 shares across 2 brokers, weighted avg cost = (20*100 + 10*160)/30 = 120.
	nvda := sum.Holdings[0]
	if nvda.Symbol != "NVDA" || !nvda.Shares.Equal(decimal.NewFromInt(30)) {
		t.Fatalf("unexpected NVDA row: %+v", nvda)
	}
	if nvda.AvgCost == nil || !nvda.AvgCost.Equal(decimal.NewFromInt(120)) {
		t.Fatalf("expected NVDA weighted avg cost 120, got %v", nvda.AvgCost)
	}
	if nvda.UnrealizedPL == nil || !nvda.UnrealizedPL.Equal(decimal.NewFromInt(900)) {
		t.Fatalf("expected NVDA unrealized P&L +900, got %v", nvda.UnrealizedPL)
	}

	// VOO has nil cost basis -> UnrealizedPL must be nil.
	voo := sum.Holdings[1]
	if voo.Symbol != "VOO" || voo.UnrealizedPL != nil {
		t.Fatalf("expected VOO UnrealizedPL nil, got %+v", voo)
	}

	// 2. Scoped summary for Fidelity (AccountID = 4).
	fid := ComputeSummary("USD", 4, accounts, holdings, quotes)
	if len(fid.Holdings) != 1 || fid.Holdings[0].HoldingID != 12 || !fid.ScopedTotalBase.Equal(decimal.NewFromInt(1500)) {
		t.Fatalf("unexpected Fidelity filtered summary: %+v", fid)
	}

	// 3. Hybrid History Engine: recorded snapshot on Dec 10, today Dec 11, backfill prior to Dec 10.
	now := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	historyMap := map[string]map[string]decimal.Decimal{
		"NVDA": {
			"2026-12-04": decimal.NewFromInt(130),
			"2026-12-08": decimal.NewFromInt(140),
		},
		"VOO": {
			"2026-12-04": decimal.NewFromInt(480),
			"2026-12-08": decimal.NewFromInt(490),
		},
	}
	snapDec10 := domain.NetWorthSnapshot{
		Date:          "2026-12-10",
		BaseCurrency:  "USD",
		TotalNetWorth: decimal.NewFromInt(29900),
		TotalCash:     decimal.NewFromInt(25000),
		TotalInvested: decimal.NewFromInt(4900),
	}

	series := BuildHistorySeries(now, domain.Range1W, 0, sum, accounts, holdings, quotes, historyMap, []domain.NetWorthSnapshot{snapDec10})
	if len(series.Points) != 8 { // Dec 4 .. Dec 11 inclusive
		t.Fatalf("expected 8 daily points for 1W, got %d", len(series.Points))
	}
	if !series.HasEstimated || series.FirstSnapshotDate != "2026-12-10" {
		t.Fatalf("expected hybrid series with first snapshot 2026-12-10, got %+v", series)
	}
	// Dec 04 should be estimated: ~25000 + 30*130 (3900) + 1.5*480 (720) = ~29620
	if !series.Points[0].Estimated || !series.Points[0].Value.Round(0).Equal(decimal.NewFromInt(29620)) {
		t.Fatalf("unexpected Dec 04 backfilled point: %+v", series.Points[0])
	}
	// Dec 10 should be exact snapshot 29900 and NOT estimated.
	dec10Pt := series.Points[6]
	if dec10Pt.DateStr != "2026-12-10" || dec10Pt.Estimated || !dec10Pt.Value.Equal(decimal.NewFromInt(29900)) {
		t.Fatalf("unexpected Dec 10 snapshot point: %+v", dec10Pt)
	}
}
