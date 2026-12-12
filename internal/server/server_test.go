package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JasonHonKL/Myrida/internal/api"
	"github.com/JasonHonKL/Myrida/internal/client"
	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/JasonHonKL/Myrida/internal/store"
)

func TestServerClientRESTWorkflow(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "server_test.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	srv := New(st, nil, Config{Version: "0.3.0-test", PollInterval: time.Minute})
	cl := client.NewHandlerClient(srv.Handler(), "test-daemon")
	ctx := context.Background()

	// 1. Health check
	health, err := cl.Health(ctx)
	if err != nil || health.Status != "ok" {
		t.Fatalf("Health failed: %+v, err=%v", health, err)
	}

	// 2. Seed Demo Quant Portfolio via REST API
	if err := cl.SeedDemoPortfolio(ctx); err != nil {
		t.Fatalf("SeedDemoPortfolio failed: %v", err)
	}

	ws, err := cl.GetWorkspace(ctx, api.WorkspaceQuery{
		TimeRange:   domain.Range1M,
		BtSymbol:    "NVDA",
		BtRange:     domain.Range1Y,
		QuoteSymbol: "NVDA",
		QuoteRange:  domain.Range1Y,
	})
	if err != nil {
		t.Fatalf("GetWorkspace failed: %v", err)
	}
	if len(ws.Accounts) != 4 || !ws.GlobalSummary.TotalNetWorth.IsPositive() {
		t.Fatalf("expected 4 demo accounts and positive net worth, got accts=%d nw=%s", len(ws.Accounts), ws.GlobalSummary.TotalNetWorth)
	}
	if !ws.PortfolioRisk.HasData || ws.PortfolioRisk.VaR95DailyBase <= 0 || !ws.PortfolioRisk.HasBenchmark {
		t.Fatalf("expected full portfolio risk VaR & SPY Beta from demo seed, got %+v", ws.PortfolioRisk)
	}
	if ws.SecurityDetail == nil || !ws.SecurityDetail.HasData || len(ws.SecurityDetail.StrategyMatrix) == 0 {
		t.Fatalf("expected <DES> SecurityDetail with multi-strategy matrix, got %+v", ws.SecurityDetail)
	}
	if ws.Backtest == nil || ws.Backtest.BarCount < 100 {
		t.Fatalf("expected NVDA backtest tearsheet, got %+v", ws.Backtest)
	}
	if !ws.RiskAnalytics.HasData || len(ws.RiskAnalytics.Contributions) == 0 || len(ws.RiskAnalytics.CorrelationMatrix) == 0 {
		t.Fatalf("expected risk analytics, got %+v", ws.RiskAnalytics)
	}
	if ws.RiskAnalytics.FactorPnL.HasData != (len(ws.RiskAnalytics.FactorPnL.Factors) > 0) {
		t.Fatalf("inconsistent factor P&L payload: %+v", ws.RiskAnalytics.FactorPnL)
	}
	live := srv.liveSnapshot()
	if live.NetWorth <= 0 || len(live.MarketTape) == 0 || len(live.Positions) == 0 {
		t.Fatalf("expected live snapshot with positions and tape, got %+v", live)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/export/risk.csv", nil)
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("risk CSV status = %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "text/csv") {
		t.Fatalf("risk CSV content-type = %q", got)
	}
	csvBody := rec.Body.String()
	for _, want := range []string{"Risk Attribution", "Factor Exposure", "Factor P&L Attribution", "Stress Scenarios", "Worst Sessions", "NVDA"} {
		if !strings.Contains(csvBody, want) {
			t.Fatalf("risk CSV missing %q", want)
		}
	}

	// 3. Save custom DSL strategy over REST
	savedStrat, err := cl.SaveStrategy(ctx, domain.QuantStrategy{
		Name:           "REST Alpha Strategy",
		Description:    "Server-validated DSL rule",
		EntryRule:      "rsi(14) < 46 and close > sma(30)",
		ExitRule:       "rsi(14) > 72",
		StopLossPct:    5.5,
		FeeBps:         5,
		InitialCapital: 15000,
	})
	if err != nil || savedStrat.ID == 0 {
		t.Fatalf("SaveStrategy failed: %+v, err=%v", savedStrat, err)
	}

	// 4. Export CSV + Tearsheet JSON over REST
	exp, err := cl.ExportWorkspace(ctx, api.ExportRequest{
		BtSymbol:   "NVDA",
		BtRange:    domain.Range1Y,
		StrategyID: savedStrat.ID,
	})
	if err != nil {
		t.Fatalf("ExportWorkspace failed: %v", err)
	}
	if _, err := os.Stat(exp.PortfolioCSVPath); err != nil {
		t.Fatalf("expected exported CSV file at %s: %v", exp.PortfolioCSVPath, err)
	}
	if _, err := os.Stat(exp.TearsheetJSONPath); err != nil {
		t.Fatalf("expected exported JSON file at %s: %v", exp.TearsheetJSONPath, err)
	}

	// 5. Reset portfolio data
	if err := cl.ResetPortfolio(ctx); err != nil {
		t.Fatalf("ResetPortfolio failed: %v", err)
	}
	wsAfter, err := cl.GetWorkspace(ctx, api.WorkspaceQuery{})
	if err != nil || len(wsAfter.Accounts) != 0 {
		t.Fatalf("expected 0 accounts after reset, got %d (err=%v)", len(wsAfter.Accounts), err)
	}
}
