package store

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/shopspring/decimal"
)

func TestPriceAlertLifecycle(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "alerts.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	if _, err := st.CreatePriceAlert("", domain.AlertAbove, decimal.NewFromInt(100), ""); err == nil {
		t.Fatal("expected empty symbol to fail")
	}
	if _, err := st.CreatePriceAlert("NVDA", "SIDEWAYS", decimal.NewFromInt(100), ""); err == nil {
		t.Fatal("expected invalid condition to fail")
	}
	if _, err := st.CreatePriceAlert("NVDA", domain.AlertAbove, decimal.Zero, ""); err == nil {
		t.Fatal("expected zero target to fail")
	}

	above, err := st.CreatePriceAlert("nvda", domain.AlertAbove, decimal.RequireFromString("150"), "breakout")
	if err != nil {
		t.Fatalf("create above alert: %v", err)
	}
	if above.Symbol != "NVDA" || above.Status != domain.AlertArmed || above.Target.String() != "150" {
		t.Fatalf("unexpected alert: %+v", above)
	}

	below, err := st.CreatePriceAlert("AAPL", domain.AlertBelow, decimal.RequireFromString("180"), "support")
	if err != nil {
		t.Fatalf("create below alert: %v", err)
	}

	// Below the level: nothing fires.
	fired, err := st.EvaluatePriceAlerts(map[string]domain.Quote{
		"NVDA": {Symbol: "NVDA", Price: decimal.RequireFromString("149.50")},
		"AAPL": {Symbol: "AAPL", Price: decimal.RequireFromString("185")},
	})
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if len(fired) != 0 {
		t.Fatalf("expected no triggers, got %+v", fired)
	}

	// NVDA crosses above while AAPL drops to its floor.
	fired, err = st.EvaluatePriceAlerts(map[string]domain.Quote{
		"NVDA": {Symbol: "NVDA", Price: decimal.RequireFromString("151.25")},
		"AAPL": {Symbol: "AAPL", Price: decimal.RequireFromString("179.90")},
	})
	if err != nil {
		t.Fatalf("evaluate crossing: %v", err)
	}
	if len(fired) != 2 {
		t.Fatalf("expected both alerts to fire, got %+v", fired)
	}
	for _, alert := range fired {
		if alert.Status != domain.AlertTriggered || alert.TriggeredAt == nil || alert.TriggeredPrice == nil {
			t.Fatalf("alert did not record trigger state: %+v", alert)
		}
	}

	// A second evaluation must not fire the same alert again.
	fired, err = st.EvaluatePriceAlerts(map[string]domain.Quote{
		"NVDA": {Symbol: "NVDA", Price: decimal.RequireFromString("155")},
	})
	if err != nil {
		t.Fatalf("second evaluate: %v", err)
	}
	if len(fired) != 0 {
		t.Fatalf("expected no duplicate triggers, got %+v", fired)
	}

	alerts, err := st.ListPriceAlerts()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(alerts) != 2 || alerts[0].Status != domain.AlertTriggered {
		t.Fatalf("expected two triggered alerts first, got %+v", alerts)
	}

	rearmed, err := st.RearmPriceAlert(above.ID)
	if err != nil {
		t.Fatalf("rearm: %v", err)
	}
	if rearmed.Status != domain.AlertArmed || rearmed.TriggeredAt != nil || rearmed.TriggeredPrice != nil {
		t.Fatalf("rearm did not clear trigger state: %+v", rearmed)
	}

	symbols, err := st.ListArmedAlertSymbols()
	if err != nil {
		t.Fatalf("armed symbols: %v", err)
	}
	if len(symbols) != 1 || symbols[0] != "NVDA" {
		t.Fatalf("expected only NVDA armed, got %v", symbols)
	}

	if err := st.DeletePriceAlert(below.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := st.DeletePriceAlert(below.ID); err == nil {
		t.Fatal("expected deleting a missing alert to fail")
	}
	alerts, _ = st.ListPriceAlerts()
	if len(alerts) != 1 || alerts[0].ID != above.ID {
		t.Fatalf("expected only the re-armed alert to remain, got %+v", alerts)
	}
}

func TestPriceAlertTriggeredAtIsUTC(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "alerts_time.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	alert, err := st.CreatePriceAlert("SPY", domain.AlertAbove, decimal.NewFromInt(500), "")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	fired, err := st.EvaluatePriceAlerts(map[string]domain.Quote{
		"SPY": {Symbol: "SPY", Price: decimal.NewFromInt(501), FetchedAt: time.Now()},
	})
	if err != nil || len(fired) != 1 {
		t.Fatalf("expected one trigger, fired=%+v err=%v", fired, err)
	}
	if fired[0].ID != alert.ID {
		t.Fatalf("unexpected alert id: %d", fired[0].ID)
	}
	if fired[0].TriggeredAt.Location() != time.UTC {
		t.Fatalf("expected UTC trigger timestamp, got %v", fired[0].TriggeredAt)
	}
}
