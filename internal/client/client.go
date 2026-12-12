package client

import (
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
	baseURL    string
	modeLabel  string
	httpClient *http.Client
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
		baseURL:   "http://myrida.local",
		modeLabel: label,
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

	var out api.WorkspaceResponse
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/workspace?"+params.Encode(), nil, &out)
	return out, err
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
