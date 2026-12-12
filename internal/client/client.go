package client

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/JasonHonKL/Myrida/internal/api"
	"github.com/JasonHonKL/Myrida/internal/domain"
)

type Client struct {
	baseURL      string
	modeLabel    string
	isInMemory   bool
	httpClient   *http.Client
	streamClient *http.Client
}

func New(baseURL string) *Client {
	clean := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if clean == "" {
		clean = "http://127.0.0.1:7788"
	}
	if !strings.HasPrefix(clean, "http://") && !strings.HasPrefix(clean, "https://") {
		clean = "http://" + clean
	}
	return &Client{
		baseURL:   clean,
		modeLabel: strings.TrimPrefix(strings.TrimPrefix(clean, "http://"), "https://"),
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		streamClient: &http.Client{
			Timeout: 0, // SSE stream stays open continuously
		},
	}
}

type handlerTransport struct {
	handler http.Handler
}

func (t handlerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	t.handler.ServeHTTP(rec, req)
	return rec.Result(), nil
}

// NewHandlerClient routes all HTTP/JSON API requests directly through an http.Handler
// (used for in-process fallback and hermetic client-server integration tests).
func NewHandlerClient(handler http.Handler, label string) *Client {
	if label == "" {
		label = "local-daemon"
	}
	return &Client{
		baseURL:    "http://myrida.local",
		modeLabel:  label,
		isInMemory: true,
		httpClient: &http.Client{
			Transport: handlerTransport{handler: handler},
			Timeout:   10 * time.Second,
		},
	}
}

func (c *Client) BaseURL() string {
	return c.baseURL
}

func (c *Client) ModeLabel() string {
	return c.modeLabel
}

func (c *Client) SetModeLabel(label string) {
	c.modeLabel = label
}

func (c *Client) SupportsSSE() bool {
	return c != nil && !c.isInMemory && c.streamClient != nil
}

// StreamNextTick opens or reads from /api/v1/stream?once=1 or reads SSE frames over a persistent connection.
// SubscribeSSE runs in a background goroutine and invokes onSnap on every "snapshot"/"tick" SSE frame.
func (c *Client) SubscribeSSE(ctx context.Context, onSnap func(api.LiveSnapshot)) error {
	if !c.SupportsSSE() {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/v1/stream", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")

	resp, err := c.streamClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("stream HTTP %d", resp.StatusCode)
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		raw := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if raw == "" {
			continue
		}
		var snap api.LiveSnapshot
		if err := json.Unmarshal([]byte(raw), &snap); err == nil {
			onSnap(snap)
		}
	}
	return scanner.Err()
}

func (c *Client) Health(ctx context.Context) (api.HealthResponse, error) {
	var out api.HealthResponse
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/health", nil, &out)
	return out, err
}

func (c *Client) GetWorkspace(ctx context.Context, q api.WorkspaceQuery) (api.WorkspaceResponse, error) {
	params := url.Values{}
	params.Set("filter_account_id", strconv.FormatInt(q.FilterAccountID, 10))
	if q.TimeRange != "" {
		params.Set("range", string(q.TimeRange))
	}
	if q.DiscoverCat != "" {
		params.Set("discover_cat", q.DiscoverCat)
	}
	if q.DiscoverSort != "" {
		params.Set("discover_sort", string(q.DiscoverSort))
	}
	if q.StrategyID > 0 {
		params.Set("strategy_id", strconv.FormatInt(q.StrategyID, 10))
	}
	if q.BtSymbol != "" {
		params.Set("bt_symbol", q.BtSymbol)
	}
	if q.BtRange != "" {
		params.Set("bt_range", string(q.BtRange))
	}
	if q.QuoteSymbol != "" {
		params.Set("quote_symbol", q.QuoteSymbol)
	}
	if q.QuoteRange != "" {
		params.Set("quote_range", string(q.QuoteRange))
	}
	if q.IncludeQuantSession {
		params.Set("include_quant_session", "1")
	}

	var out api.WorkspaceResponse
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/workspace?"+params.Encode(), nil, &out)
	return out, err
}

func (c *Client) GetNews(ctx context.Context, query string, symbols []string, limit int) (api.NewsResponse, error) {
	params := url.Values{}
	if strings.TrimSpace(query) != "" {
		params.Set("q", strings.TrimSpace(query))
	}
	if len(symbols) > 0 {
		params.Set("symbols", strings.Join(symbols, ","))
	}
	if limit > 0 {
		params.Set("limit", strconv.Itoa(limit))
	}
	var out api.NewsResponse
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/news?"+params.Encode(), nil, &out)
	return out, err
}

func (c *Client) ListOrders(ctx context.Context, status string, limit int) ([]domain.PaperOrder, error) {
	params := url.Values{}
	if status != "" {
		params.Set("status", status)
	}
	if limit > 0 {
		params.Set("limit", strconv.Itoa(limit))
	}
	var out []domain.PaperOrder
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/orders?"+params.Encode(), nil, &out)
	return out, err
}

func (c *Client) ListPriceAlerts(ctx context.Context) ([]api.PriceAlert, error) {
	var out []api.PriceAlert
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/alerts", nil, &out)
	return out, err
}

func (c *Client) CreatePriceAlert(ctx context.Context, req api.CreatePriceAlertRequest) (api.PriceAlert, error) {
	var out api.PriceAlert
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/alerts", req, &out)
	return out, err
}

func (c *Client) DeletePriceAlert(ctx context.Context, id int64) error {
	return c.doJSON(ctx, http.MethodDelete, fmt.Sprintf("/api/v1/alerts/%d", id), nil, nil)
}

func (c *Client) RearmPriceAlert(ctx context.Context, id int64) (api.PriceAlert, error) {
	var out api.PriceAlert
	err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/alerts/%d/rearm", id), nil, &out)
	return out, err
}

func (c *Client) CreateOrder(ctx context.Context, req api.CreatePaperOrderRequest) (domain.PaperOrder, error) {
	var out domain.PaperOrder
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/orders", req, &out)
	return out, err
}

func (c *Client) CancelOrder(ctx context.Context, id int64) (domain.PaperOrder, error) {
	var out domain.PaperOrder
	err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/orders/%d/cancel", id), nil, &out)
	return out, err
}

func (c *Client) FillOrder(ctx context.Context, id int64) (domain.PaperOrder, error) {
	var out domain.PaperOrder
	err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/orders/%d/fill", id), nil, &out)
	return out, err
}

func (c *Client) ListPaperLedger(ctx context.Context, limit int) ([]domain.PaperLedgerEntry, error) {
	var out []domain.PaperLedgerEntry
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/paper/ledger?limit=%d", limit), nil, &out)
	return out, err
}

func (c *Client) PostPaperDividend(ctx context.Context, req api.PostPaperDividendRequest) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/paper/dividends", req, nil)
}

func (c *Client) Refresh(ctx context.Context, req api.RefreshRequest) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/refresh", req, nil)
}

func (c *Client) UpdateSettings(ctx context.Context, req api.UpdateSettingsRequest) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/settings", req, nil)
}

func (c *Client) CreateAccount(ctx context.Context, req api.CreateAccountRequest) (domain.Account, error) {
	var out domain.Account
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/accounts", req, &out)
	return out, err
}

func (c *Client) UpdateAccount(ctx context.Context, id int64, req api.UpdateAccountRequest) error {
	return c.doJSON(ctx, http.MethodPut, fmt.Sprintf("/api/v1/accounts/%d", id), req, nil)
}

func (c *Client) DeleteAccount(ctx context.Context, id int64) error {
	return c.doJSON(ctx, http.MethodDelete, fmt.Sprintf("/api/v1/accounts/%d", id), nil, nil)
}

func (c *Client) UpsertHolding(ctx context.Context, req api.UpsertHoldingRequest) (domain.Holding, error) {
	var out domain.Holding
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/holdings", req, &out)
	return out, err
}

func (c *Client) UpdateHolding(ctx context.Context, id int64, req api.UpdateHoldingRequest) error {
	return c.doJSON(ctx, http.MethodPut, fmt.Sprintf("/api/v1/holdings/%d", id), req, nil)
}

func (c *Client) DeleteHolding(ctx context.Context, id int64) error {
	return c.doJSON(ctx, http.MethodDelete, fmt.Sprintf("/api/v1/holdings/%d", id), nil, nil)
}

func (c *Client) ToggleWatchlist(ctx context.Context, symbol, name string) (api.ToggleWatchlistResponse, error) {
	var out api.ToggleWatchlistResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/watchlist/toggle", api.ToggleWatchlistRequest{
		Symbol: symbol,
		Name:   name,
	}, &out)
	return out, err
}

func (c *Client) SearchTickers(ctx context.Context, query string) ([]domain.TickerMatch, error) {
	var out []domain.TickerMatch
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/tickers/search?q="+url.QueryEscape(query), nil, &out)
	return out, err
}

func (c *Client) EnsureTicker(ctx context.Context, req api.EnsureTickerRequest) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/tickers/ensure", req, nil)
}

func (c *Client) SaveStrategy(ctx context.Context, st domain.QuantStrategy) (domain.QuantStrategy, error) {
	var out domain.QuantStrategy
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/strategies", st, &out)
	return out, err
}

func (c *Client) DeleteStrategy(ctx context.Context, id int64) error {
	return c.doJSON(ctx, http.MethodDelete, fmt.Sprintf("/api/v1/strategies/%d", id), nil, nil)
}

func (c *Client) SeedDemoPortfolio(ctx context.Context) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/onboarding/demo", nil, nil)
}

func (c *Client) ResetPortfolio(ctx context.Context) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/onboarding/reset", nil, nil)
}

func (c *Client) ExportWorkspace(ctx context.Context, req api.ExportRequest) (api.ExportResponse, error) {
	var out api.ExportResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/export", req, &out)
	return out, err
}

func (c *Client) doJSON(ctx context.Context, method, path string, reqBody any, respOut any) error {
	var bodyReader io.Reader
	if reqBody != nil {
		raw, err := json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
		bodyReader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return err
	}
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		var apiErr api.ErrorResponse
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if json.Unmarshal(raw, &apiErr) == nil && apiErr.Error != "" {
			return errors.New(apiErr.Error)
		}
		return fmt.Errorf("server HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	if respOut != nil {
		if err := json.NewDecoder(resp.Body).Decode(respOut); err != nil {
			return fmt.Errorf("decode server response: %w", err)
		}
	}
	return nil
}
