package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/JasonHonKL/Myrida/internal/api"
	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/JasonHonKL/Myrida/internal/store"
	"github.com/shopspring/decimal"
)

func alertRequest(t *testing.T, srv *Server, method, path string, payload any) *httptest.ResponseRecorder {
	t.Helper()
	var body *bytes.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal alert request: %v", err)
		}
		body = bytes.NewReader(raw)
	} else {
		body = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, body)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	return rec
}

func decodeAlerts(t *testing.T, rec *httptest.ResponseRecorder) []api.PriceAlert {
	t.Helper()
	var alerts []api.PriceAlert
	if err := json.Unmarshal(rec.Body.Bytes(), &alerts); err != nil {
		t.Fatalf("decode alerts (HTTP %d): %v\n%s", rec.Code, err, rec.Body.String())
	}
	return alerts
}

func TestPriceAlertRESTLifecycle(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "alerts_rest.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	ctx := context.Background()
	if err := st.UpsertQuotes(ctx, []domain.Quote{{
		Symbol:    "AAPL",
		Name:      "Apple Inc.",
		Price:     decimal.NewFromInt(200),
		PrevClose: decimal.NewFromInt(199),
		Currency:  "USD",
	}}); err != nil {
		t.Fatalf("seed quote: %v", err)
	}
	srv := New(st, nil, Config{Version: "test"})

	rec := alertRequest(t, srv, http.MethodPost, "/api/v1/alerts", api.CreatePriceAlertRequest{
		Symbol:    "aapl",
		Condition: domain.AlertAbove,
		Target:    decimal.NewFromInt(210),
		Note:      "breakout confirmation",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create alert status = %d: %s", rec.Code, rec.Body.String())
	}
	var created api.PriceAlert
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created alert: %v", err)
	}
	if created.ID == 0 || created.Symbol != "AAPL" || created.Status != domain.AlertArmed || created.Condition != domain.AlertAbove {
		t.Fatalf("unexpected created alert: %+v", created)
	}
	if created.LastPrice == nil || !created.LastPrice.Equal(decimal.NewFromInt(200)) {
		t.Fatalf("expected cached last price 200, got %+v", created.LastPrice)
	}

	rec = alertRequest(t, srv, http.MethodGet, "/api/v1/alerts", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list alerts status = %d", rec.Code)
	}
	if alerts := decodeAlerts(t, rec); len(alerts) != 1 || alerts[0].Status != domain.AlertArmed {
		t.Fatalf("expected one armed alert, got %+v", alerts)
	}

	// Validation: zero target is rejected.
	rec = alertRequest(t, srv, http.MethodPost, "/api/v1/alerts", api.CreatePriceAlertRequest{
		Symbol: "AAPL", Condition: domain.AlertAbove, Target: decimal.Zero,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for zero target, got %d: %s", rec.Code, rec.Body.String())
	}

	// Simulate a quote sync crossing the level.
	if err := st.UpsertQuotes(ctx, []domain.Quote{{
		Symbol: "AAPL", Price: decimal.NewFromInt(215), PrevClose: decimal.NewFromInt(213), Currency: "USD",
	}}); err != nil {
		t.Fatalf("update quote: %v", err)
	}
	quotes, _ := st.GetQuotesMap()
	fired := srv.evaluatePriceAlerts([]domain.Quote{quotes["AAPL"]})
	if len(fired) != 1 || fired[0].ID != created.ID {
		t.Fatalf("expected the alert to fire, got %+v", fired)
	}

	rec = alertRequest(t, srv, http.MethodGet, "/api/v1/alerts", nil)
	alerts := decodeAlerts(t, rec)
	if len(alerts) != 1 || alerts[0].Status != domain.AlertTriggered || alerts[0].TriggeredPrice == nil {
		t.Fatalf("expected triggered alert payload, got %+v", alerts)
	}

	// The SSE pump reports each trigger exactly once.
	seen := make(map[int64]bool)
	fresh := srv.pendingTriggeredAlerts(seen)
	if len(fresh) != 1 || fresh[0].ID != created.ID {
		t.Fatalf("expected one fresh SSE alert, got %+v", fresh)
	}
	if again := srv.pendingTriggeredAlerts(seen); len(again) != 0 {
		t.Fatalf("expected no duplicate SSE alerts, got %+v", again)
	}

	// Re-arm clears the trigger and returns the alert to ARMED.
	rec = alertRequest(t, srv, http.MethodPost, "/api/v1/alerts/"+strconv.FormatInt(created.ID, 10)+"/rearm", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("rearm status = %d: %s", rec.Code, rec.Body.String())
	}
	var rearmed api.PriceAlert
	if err := json.Unmarshal(rec.Body.Bytes(), &rearmed); err != nil {
		t.Fatalf("decode rearmed alert: %v", err)
	}
	if rearmed.Status != domain.AlertArmed || rearmed.TriggeredAt != nil {
		t.Fatalf("expected re-armed alert, got %+v", rearmed)
	}

	// Creating a level that is already met fires immediately.
	rec = alertRequest(t, srv, http.MethodPost, "/api/v1/alerts", api.CreatePriceAlertRequest{
		Symbol: "AAPL", Condition: domain.AlertBelow, Target: decimal.NewFromInt(300),
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create immediately-met alert status = %d: %s", rec.Code, rec.Body.String())
	}
	var immediate api.PriceAlert
	if err := json.Unmarshal(rec.Body.Bytes(), &immediate); err != nil {
		t.Fatalf("decode immediate alert: %v", err)
	}
	if immediate.Status != domain.AlertTriggered {
		t.Fatalf("expected immediately triggered alert, got %+v", immediate)
	}

	// Delete the original alert and confirm it is gone.
	rec = alertRequest(t, srv, http.MethodDelete, "/api/v1/alerts/"+strconv.FormatInt(created.ID, 10), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status = %d: %s", rec.Code, rec.Body.String())
	}
	rec = alertRequest(t, srv, http.MethodDelete, "/api/v1/alerts/"+strconv.FormatInt(created.ID, 10), nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 deleting missing alert, got %d", rec.Code)
	}
	rec = alertRequest(t, srv, http.MethodGet, "/api/v1/alerts", nil)
	alerts = decodeAlerts(t, rec)
	if len(alerts) != 1 || alerts[0].ID != immediate.ID {
		t.Fatalf("expected only the immediate alert to remain, got %+v", alerts)
	}
}

func TestPriceAlertIncludedInWorkspace(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "alerts_ws.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	ctx := context.Background()
	if _, err := st.CreatePriceAlert("NVDA", domain.AlertAbove, decimal.NewFromInt(500), "all-time high"); err != nil {
		t.Fatalf("create alert: %v", err)
	}
	if err := st.UpsertQuotes(ctx, []domain.Quote{{
		Symbol: "NVDA", Price: decimal.NewFromInt(480), PrevClose: decimal.NewFromInt(475), Currency: "USD",
	}}); err != nil {
		t.Fatalf("seed quote: %v", err)
	}
	srv := New(st, nil, Config{Version: "test"})

	rec := alertRequest(t, srv, http.MethodGet, "/api/v1/workspace?quote_symbol=NVDA&bt_symbol=NVDA", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("workspace status = %d: %s", rec.Code, rec.Body.String())
	}
	var ws api.WorkspaceResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &ws); err != nil {
		t.Fatalf("decode workspace: %v", err)
	}
	if len(ws.PriceAlerts) != 1 {
		t.Fatalf("expected workspace to include the price alert, got %+v", ws.PriceAlerts)
	}
	alert := ws.PriceAlerts[0]
	if alert.Symbol != "NVDA" || alert.Status != domain.AlertArmed || alert.LastPrice == nil {
		t.Fatalf("unexpected workspace alert: %+v", alert)
	}
}
