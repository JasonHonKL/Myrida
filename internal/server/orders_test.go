package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/JasonHonKL/Myrida/internal/api"
	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/JasonHonKL/Myrida/internal/store"
	"github.com/shopspring/decimal"
)

func orderRequest(t *testing.T, srv *Server, method, path string, payload any) *httptest.ResponseRecorder {
	t.Helper()
	var body *bytes.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal request: %v", err)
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

func decodeOrder(t *testing.T, rec *httptest.ResponseRecorder) domain.PaperOrder {
	t.Helper()
	var order domain.PaperOrder
	if err := json.Unmarshal(rec.Body.Bytes(), &order); err != nil {
		t.Fatalf("decode order (HTTP %d): %v\n%s", rec.Code, err, rec.Body.String())
	}
	return order
}

func createOrderPayload(accountID int64, side domain.OrderSide, orderType domain.OrderType, qty float64, limit *float64) api.CreatePaperOrderRequest {
	req := api.CreatePaperOrderRequest{
		AccountID: accountID,
		Symbol:    "AAPL",
		Side:      side,
		OrderType: orderType,
		Quantity:  decimal.NewFromFloat(qty),
		Strategy:  "Momentum",
		Notes:     "test ticket",
	}
	if limit != nil {
		value := decimal.NewFromFloat(*limit)
		req.LimitPrice = &value
	}
	return req
}

func TestPaperOrderLifecycle(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "orders.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	ctx := context.Background()

	account, err := st.CreateAccount("Paper Broker", domain.AccountBroker, "USD", decimal.NewFromInt(100_000))
	if err != nil {
		t.Fatalf("create account: %v", err)
	}
	if err := st.UpsertQuotes(ctx, []domain.Quote{{
		Symbol:    "AAPL",
		Name:      "Apple Inc.",
		Price:     decimal.NewFromInt(200),
		PrevClose: decimal.NewFromInt(199),
		Currency:  "USD",
		FetchedAt: time.Now(),
	}}); err != nil {
		t.Fatalf("upsert quote: %v", err)
	}
	srv := New(st, nil, Config{Version: "test"})

	// Market BUY fills immediately and updates cash/holdings.
	buy := createOrderPayload(account.ID, domain.OrderBuy, domain.OrderMarket, 10, nil)
	rec := orderRequest(t, srv, http.MethodPost, "/api/v1/orders", buy)
	if rec.Code != http.StatusCreated {
		t.Fatalf("market buy status = %d: %s", rec.Code, rec.Body.String())
	}
	buyOrder := decodeOrder(t, rec)
	if buyOrder.Status != domain.OrderFilled || !buyOrder.FilledQty.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("market buy not filled: %+v", buyOrder)
	}
	if buyOrder.AvgFillPrice == nil || !buyOrder.AvgFillPrice.Equal(decimal.NewFromInt(200)) {
		t.Fatalf("fill price = %v, want 200", buyOrder.AvgFillPrice)
	}
	updatedAccount, _ := st.GetAccount(account.ID)
	if !updatedAccount.CashBalance.Equal(decimal.RequireFromString("97999.65")) {
		t.Fatalf("cash after buy = %s, want 97999.65", updatedAccount.CashBalance)
	}
	if !buyOrder.Fees.Equal(decimal.RequireFromString("0.35")) || !buyOrder.RealizedPnL.Equal(decimal.RequireFromString("-0.35")) {
		t.Fatalf("fee/realized = %s/%s, want 0.35/-0.35", buyOrder.Fees, buyOrder.RealizedPnL)
	}
	if buyOrder.Strategy != "Momentum" {
		t.Fatalf("strategy = %q, want Momentum", buyOrder.Strategy)
	}
	holding, err := st.GetHoldingByAccountSymbol(account.ID, "AAPL")
	if err != nil || !holding.Shares.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("holding after buy = %+v, err=%v", holding, err)
	}
	if len(buyOrder.Events) < 2 || buyOrder.Events[len(buyOrder.Events)-1].EventType != "FILLED" {
		t.Fatalf("expected audit events, got %+v", buyOrder.Events)
	}

	// Working limit order, then auto-fill when quote crosses the limit.
	limit := 210.0
	working := createOrderPayload(account.ID, domain.OrderBuy, domain.OrderLimit, 5, &limit)
	rec = orderRequest(t, srv, http.MethodPost, "/api/v1/orders", working)
	workingOrder := decodeOrder(t, rec)
	if workingOrder.Status != domain.OrderFilled {
		t.Fatalf("marketable limit status = %s, want FILLED", workingOrder.Status)
	}

	// A non-marketable limit stays OPEN, then fills after the quote crosses.
	below := 100.0
	openReq := createOrderPayload(account.ID, domain.OrderBuy, domain.OrderLimit, 4, &below)
	rec = orderRequest(t, srv, http.MethodPost, "/api/v1/orders", openReq)
	openOrder := decodeOrder(t, rec)
	if openOrder.Status != domain.OrderOpen {
		t.Fatalf("limit status = %s, want OPEN", openOrder.Status)
	}
	if err := st.UpsertQuotes(ctx, []domain.Quote{{
		Symbol:    "AAPL",
		Name:      "Apple Inc.",
		Price:     decimal.NewFromInt(95),
		PrevClose: decimal.NewFromInt(96),
		Currency:  "USD",
		FetchedAt: time.Now(),
	}}); err != nil {
		t.Fatalf("update quote: %v", err)
	}
	srv.fillWorkingOrders()
	autoFilled, err := st.LoadPaperOrderWithEvents(openOrder.ID)
	if err != nil || autoFilled.Status != domain.OrderFilled {
		t.Fatalf("auto-fill order = %+v, err=%v", autoFilled, err)
	}

	// Cancel a working order.
	cancelLimit := 50.0
	cancelReq := createOrderPayload(account.ID, domain.OrderBuy, domain.OrderLimit, 3, &cancelLimit)
	rec = orderRequest(t, srv, http.MethodPost, "/api/v1/orders", cancelReq)
	cancelOrder := decodeOrder(t, rec)
	rec = orderRequest(t, srv, http.MethodPost, "/api/v1/orders/"+strconv.FormatInt(cancelOrder.ID, 10)+"/cancel", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("cancel status = %d: %s", rec.Code, rec.Body.String())
	}
	if cancelled := decodeOrder(t, rec); cancelled.Status != domain.OrderCancelled {
		t.Fatalf("cancel status = %s", cancelled.Status)
	}

	// Market SELL fills and reduces the position.
	sell := createOrderPayload(account.ID, domain.OrderSell, domain.OrderMarket, 2, nil)
	rec = orderRequest(t, srv, http.MethodPost, "/api/v1/orders", sell)
	sellOrder := decodeOrder(t, rec)
	if sellOrder.Status != domain.OrderFilled {
		t.Fatalf("market sell status = %s, want FILLED", sellOrder.Status)
	}
	soldHolding, err := st.GetHoldingByAccountSymbol(account.ID, "AAPL")
	if err != nil || soldHolding.Shares.LessThan(decimal.NewFromInt(17)) {
		t.Fatalf("holding after sell = %+v, err=%v", soldHolding, err)
	}

	// Rejected ticket is persisted for audit.
	huge := createOrderPayload(account.ID, domain.OrderBuy, domain.OrderMarket, 1_000_000, nil)
	rec = orderRequest(t, srv, http.MethodPost, "/api/v1/orders", huge)
	rejected := decodeOrder(t, rec)
	if rejected.Status != domain.OrderRejected {
		t.Fatalf("huge order status = %s, want REJECTED", rejected.Status)
	}
	if len(rejected.Events) == 0 || !strings.Contains(rejected.Events[len(rejected.Events)-1].Message, "insufficient cash") {
		t.Fatalf("expected rejection audit event, got %+v", rejected.Events)
	}

	// SHORT opens a negative position; COVER realises P&L.
	if err := st.UpsertQuotes(ctx, []domain.Quote{{
		Symbol:    "TSLA",
		Name:      "Tesla Inc.",
		Price:     decimal.NewFromInt(100),
		PrevClose: decimal.NewFromInt(99),
		Currency:  "USD",
		FetchedAt: time.Now(),
	}}); err != nil {
		t.Fatalf("upsert TSLA quote: %v", err)
	}
	shortReq := createOrderPayload(account.ID, domain.OrderShort, domain.OrderMarket, 10, nil)
	shortReq.Symbol = "TSLA"
	shortReq.Strategy = "Mean reversion"
	rec = orderRequest(t, srv, http.MethodPost, "/api/v1/orders", shortReq)
	shortOrder := decodeOrder(t, rec)
	if shortOrder.Status != domain.OrderFilled || !shortOrder.RealizedPnL.Equal(decimal.RequireFromString("-0.35")) {
		t.Fatalf("short order = %+v", shortOrder)
	}
	shortHolding, err := st.GetHoldingByAccountSymbol(account.ID, "TSLA")
	if err != nil || !shortHolding.Shares.Equal(decimal.NewFromInt(-10)) || shortHolding.AvgCost == nil || !shortHolding.AvgCost.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("short holding = %+v, err=%v", shortHolding, err)
	}
	if err := st.UpsertQuotes(ctx, []domain.Quote{{
		Symbol:    "TSLA",
		Name:      "Tesla Inc.",
		Price:     decimal.NewFromInt(80),
		PrevClose: decimal.NewFromInt(82),
		Currency:  "USD",
		FetchedAt: time.Now(),
	}}); err != nil {
		t.Fatalf("update TSLA quote: %v", err)
	}
	coverReq := createOrderPayload(account.ID, domain.OrderCover, domain.OrderMarket, 10, nil)
	coverReq.Symbol = "TSLA"
	coverReq.Strategy = "Mean reversion"
	rec = orderRequest(t, srv, http.MethodPost, "/api/v1/orders", coverReq)
	coverOrder := decodeOrder(t, rec)
	if coverOrder.Status != domain.OrderFilled || !coverOrder.RealizedPnL.Equal(decimal.RequireFromString("199.65")) {
		t.Fatalf("cover order = %+v, want realized 199.65", coverOrder)
	}
	if _, err := st.GetHoldingByAccountSymbol(account.ID, "TSLA"); err == nil {
		t.Fatalf("TSLA position should be flat after cover")
	}
	// Selling without a long position is rejected instead of silently shorting.
	badSell := createOrderPayload(account.ID, domain.OrderSell, domain.OrderMarket, 1, nil)
	badSell.Symbol = "TSLA"
	rec = orderRequest(t, srv, http.MethodPost, "/api/v1/orders", badSell)
	if rejectedSell := decodeOrder(t, rec); rejectedSell.Status != domain.OrderRejected {
		t.Fatalf("naked SELL status = %s, want REJECTED", rejectedSell.Status)
	}

	// Dividend posting credits long holders, debits shorts and writes the ledger.
	div := api.PostPaperDividendRequest{Symbol: "AAPL", PerShare: decimal.RequireFromString("0.5"), Notes: "test dividend"}
	rec = orderRequest(t, srv, http.MethodPost, "/api/v1/paper/dividends", div)
	if rec.Code != http.StatusCreated {
		t.Fatalf("dividend status = %d: %s", rec.Code, rec.Body.String())
	}
	ledgerRec := orderRequest(t, srv, http.MethodGet, "/api/v1/paper/ledger", nil)
	var entries []domain.PaperLedgerEntry
	if err := json.Unmarshal(ledgerRec.Body.Bytes(), &entries); err != nil || len(entries) != 1 || entries[0].EntryType != "DIVIDEND" {
		t.Fatalf("ledger = %+v, err=%v", entries, err)
	}
	if !entries[0].Amount.Equal(decimal.RequireFromString("8.5")) {
		t.Fatalf("dividend amount = %s, want 8.5", entries[0].Amount)
	}

	// List and CSV export contain the orders and audit trail.
	listRec := orderRequest(t, srv, http.MethodGet, "/api/v1/orders?limit=100", nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status = %d", listRec.Code)
	}
	var listed []domain.PaperOrder
	if err := json.Unmarshal(listRec.Body.Bytes(), &listed); err != nil || len(listed) < 4 {
		t.Fatalf("listed %d orders, err=%v", len(listed), err)
	}
	csvRec := orderRequest(t, srv, http.MethodGet, "/api/v1/orders/export.csv", nil)
	if csvRec.Code != http.StatusOK || !strings.Contains(csvRec.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("CSV status/content-type = %d/%q", csvRec.Code, csvRec.Header().Get("Content-Type"))
	}
	csvBody := csvRec.Body.String()
	for _, want := range []string{"Paper Order Blotter", "Audit Trail", "Strategy Attribution", "Corporate Actions", "AAPL", "SHORT", "REJECTED", "FILLED", "Momentum"} {
		if !strings.Contains(csvBody, want) {
			t.Fatalf("CSV missing %q", want)
		}
	}
}
