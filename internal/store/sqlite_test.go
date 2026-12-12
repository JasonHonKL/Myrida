package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/shopspring/decimal"
)

func TestStoreAccountsHoldingsAndSnapshots(t *testing.T) {
	dbFile := filepath.Join(t.TempDir(), "test_myrida.db")
	st, err := Open(dbFile)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer st.Close()

	if got := st.BaseCurrency(); got != "USD" {
		t.Fatalf("expected default base currency USD, got %s", got)
	}
	if err := st.SetBaseCurrency("eur"); err != nil {
		t.Fatalf("SetBaseCurrency: %v", err)
	}
	if got := st.BaseCurrency(); got != "EUR" {
		t.Fatalf("expected EUR, got %s", got)
	}

	bank, err := st.CreateAccount("Chase Checking", domain.AccountBank, "USD", decimal.RequireFromString("12450.75"))
	if err != nil {
		t.Fatalf("CreateAccount bank: %v", err)
	}
	broker, err := st.CreateAccount("IBKR", domain.AccountBroker, "USD", decimal.RequireFromString("3200.00"))
	if err != nil {
		t.Fatalf("CreateAccount broker: %v", err)
	}

	// Bank accounts cannot hold stocks.
	if _, err := st.AddOrMergeHolding(bank.ID, "AAPL", decimal.NewFromInt(5), nil); err == nil {
		t.Fatalf("expected adding stock to BANK account to fail")
	}

	// Fractional shares with optional cost basis (nil).
	h1, err := st.AddOrMergeHolding(broker.ID, "aapl", decimal.RequireFromString("0.425"), nil)
	if err != nil {
		t.Fatalf("AddOrMergeHolding fractional no cost: %v", err)
	}
	if h1.Symbol != "AAPL" || !h1.Shares.Equal(decimal.RequireFromString("0.425")) || h1.AvgCost != nil {
		t.Fatalf("unexpected holding h1: %+v", h1)
	}

	// Weighted average merge on same broker + symbol.
	cost1 := decimal.RequireFromString("100")
	if _, err := st.AddOrMergeHolding(broker.ID, "NVDA", decimal.RequireFromString("10"), &cost1); err != nil {
		t.Fatalf("AddOrMergeHolding NVDA lot 1: %v", err)
	}
	cost2 := decimal.RequireFromString("130")
	merged, err := st.AddOrMergeHolding(broker.ID, "NVDA", decimal.RequireFromString("5"), &cost2)
	if err != nil {
		t.Fatalf("AddOrMergeHolding NVDA lot 2: %v", err)
	}
	if !merged.Shares.Equal(decimal.RequireFromString("15")) {
		t.Fatalf("expected 15 merged shares, got %s", merged.Shares)
	}
	if merged.AvgCost == nil || !merged.AvgCost.Equal(decimal.RequireFromString("110")) {
		t.Fatalf("expected weighted avg cost 110, got %v", merged.AvgCost)
	}

	// Quotes & history round-trip.
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	err = st.UpsertQuotes(ctx, []domain.Quote{
		{
			Symbol:    "NVDA",
			Price:     decimal.RequireFromString("138.25"),
			PrevClose: decimal.RequireFromString("135.00"),
			Currency:  "USD",
			Name:      "NVIDIA Corp",
			FetchedAt: now,
		},
	})
	if err != nil {
		t.Fatalf("UpsertQuotes: %v", err)
	}
	qm, err := st.GetQuotesMap()
	if err != nil {
		t.Fatalf("GetQuotesMap: %v", err)
	}
	if !qm["NVDA"].Price.Equal(decimal.RequireFromString("138.25")) {
		t.Fatalf("unexpected cached quote: %+v", qm["NVDA"])
	}

	err = st.UpsertPriceHistory(ctx, []domain.HistoricalPrice{
		{Symbol: "NVDA", Date: "2026-12-01", ClosePrice: decimal.RequireFromString("131.50")},
		{Symbol: "NVDA", Date: "2026-12-02", ClosePrice: decimal.RequireFromString("133.10")},
	})
	if err != nil {
		t.Fatalf("UpsertPriceHistory: %v", err)
	}
	hm, err := st.GetPriceHistoryMap([]string{"NVDA"}, "2026-12-01")
	if err != nil {
		t.Fatalf("GetPriceHistoryMap: %v", err)
	}
	if len(hm["NVDA"]) != 2 || !hm["NVDA"]["2026-12-02"].Equal(decimal.RequireFromString("133.10")) {
		t.Fatalf("unexpected history map: %+v", hm)
	}

	// Snapshots round-trip.
	err = st.UpsertSnapshot(domain.NetWorthSnapshot{
		Date:          "2026-12-11",
		BaseCurrency:  "EUR",
		TotalNetWorth: decimal.RequireFromString("25000.50"),
		TotalCash:     decimal.RequireFromString("15000.00"),
		TotalInvested: decimal.RequireFromString("10000.50"),
	})
	if err != nil {
		t.Fatalf("UpsertSnapshot: %v", err)
	}
	snaps, err := st.ListSnapshots("EUR")
	if err != nil || len(snaps) != 1 || !snaps[0].TotalNetWorth.Equal(decimal.RequireFromString("25000.50")) {
		t.Fatalf("unexpected snapshots: %+v, err=%v", snaps, err)
	}

	// Deleting broker cascades holdings.
	if err := st.DeleteAccount(broker.ID); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}
	holdings, err := st.ListHoldings()
	if err != nil || len(holdings) != 0 {
		t.Fatalf("expected cascade delete of holdings, got %d (err=%v)", len(holdings), err)
	}
}
