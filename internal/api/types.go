package api

import (
	"encoding/json"
	"time"

	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/JasonHonKL/Myrida/internal/quant"
	"github.com/shopspring/decimal"
)

type HealthResponse struct {
	Status       string    `json:"status"`
	Version      string    `json:"version"`
	DBPath       string    `json:"db_path"`
	BaseCurrency string    `json:"base_currency"`
	ServerTime   time.Time `json:"server_time"`
}

type MarketTapeItem struct {
	Symbol       string  `json:"symbol"`
	Label        string  `json:"label"`
	Price        float64 `json:"price"`
	DayChangePct float64 `json:"day_change_pct"`
	HasQuote     bool    `json:"has_quote"`
}

type WorkspaceQuery struct {
	FilterAccountID     int64
	TimeRange           domain.TimeRange
	DiscoverCat         string
	DiscoverSort        quant.SortField
	StrategyID          int64
	BtSymbol            string
	BtRange             domain.TimeRange
	QuoteSymbol         string
	QuoteRange          domain.TimeRange
	IncludeQuantSession bool
}

type WorkspaceResponse struct {
	Version           string                          `json:"version"`
	ServerAddr        string                          `json:"server_addr"`
	DBPath            string                          `json:"db_path"`
	BaseCurrency      string                          `json:"base_currency"`
	Theme             string                          `json:"theme"`
	WeightMode        string                          `json:"weight_mode"`
	ChartStyle        string                          `json:"chart_style"`
	Onboarded         bool                            `json:"onboarded"`
	Refreshing        bool                            `json:"refreshing"`
	OfflineErr        string                          `json:"offline_err"`
	LastSyncAt        *time.Time                      `json:"last_sync_at"`
	MarketTape        []MarketTapeItem                `json:"market_tape"`
	Accounts          []domain.Account                `json:"accounts"`
	Holdings          []domain.Holding                `json:"holdings"`
	Watchlist         map[string]domain.WatchlistItem `json:"watchlist"`
	Strategies        []domain.QuantStrategy          `json:"strategies"`
	ActiveStrategyID  int64                           `json:"active_strategy_id"`
	GlobalSummary     domain.PortfolioSummary         `json:"global_summary"`
	ScopedSummary     domain.PortfolioSummary         `json:"scoped_summary"`
	GlobalHistory     domain.HistorySeries            `json:"global_history"`
	ScopedHistory     domain.HistorySeries            `json:"scoped_history"`
	PortfolioRisk     quant.PortfolioRiskMetrics      `json:"portfolio_risk"`
	RiskAnalytics     quant.RiskAnalytics             `json:"risk_analytics"`
	HoldingSparklines map[string]string               `json:"holding_sparklines"`
	ScreenerRows      []quant.ScreenerRow             `json:"screener_rows"`
	Backtest          *quant.BacktestResult           `json:"backtest"`
	BacktestErr       string                          `json:"backtest_err"`
	QuantSession      *quant.QuantSessionReport       `json:"quant_session,omitempty"`
	SecurityDetail    *quant.SecurityDeepDive         `json:"security_detail"`
	PriceAlerts       []PriceAlert                    `json:"price_alerts"`
}

type UpdateSettingsRequest struct {
	BaseCurrency *string `json:"base_currency,omitempty"`
	Theme        *string `json:"theme,omitempty"`
	WeightMode   *string `json:"weight_mode,omitempty"`
	ChartStyle   *string `json:"chart_style,omitempty"`
	Onboarded    *bool   `json:"onboarded,omitempty"`
}

type CreateAccountRequest struct {
	Name        string             `json:"name"`
	Type        domain.AccountType `json:"type"`
	Currency    string             `json:"currency"`
	CashBalance decimal.Decimal    `json:"cash_balance"`
}

type UpdateAccountRequest struct {
	Name        string          `json:"name"`
	Currency    string          `json:"currency"`
	CashBalance decimal.Decimal `json:"cash_balance"`
}

type UpsertHoldingRequest struct {
	AccountID int64            `json:"account_id"`
	Symbol    string           `json:"symbol"`
	Shares    decimal.Decimal  `json:"shares"`
	AvgCost   *decimal.Decimal `json:"avg_cost,omitempty"`
}

type UpdateHoldingRequest struct {
	Shares  decimal.Decimal  `json:"shares"`
	AvgCost *decimal.Decimal `json:"avg_cost,omitempty"`
}

type ToggleWatchlistRequest struct {
	Symbol string `json:"symbol"`
	Name   string `json:"name"`
}

type ToggleWatchlistResponse struct {
	Symbol string `json:"symbol"`
	Added  bool   `json:"added"`
}

type EnsureTickerRequest struct {
	Symbol   string           `json:"symbol"`
	Name     string           `json:"name"`
	Category string           `json:"category"`
	Range    domain.TimeRange `json:"range"`
}

type RefreshRequest struct {
	IncludeHistory bool             `json:"include_history"`
	ExtraSymbols   []string         `json:"extra_symbols,omitempty"`
	HistoryRange   domain.TimeRange `json:"history_range,omitempty"`
}

type ExportRequest struct {
	BtSymbol   string           `json:"bt_symbol"`
	BtRange    domain.TimeRange `json:"bt_range"`
	StrategyID int64            `json:"strategy_id"`
}

type ExportResponse struct {
	PortfolioCSVPath  string `json:"portfolio_csv_path"`
	TearsheetJSONPath string `json:"tearsheet_json_path"`
}

type NewsItem struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Link        string    `json:"link"`
	Source      string    `json:"source"`
	PublishedAt time.Time `json:"published_at"`
	Summary     string    `json:"summary"`
	Tickers     []string  `json:"tickers,omitempty"`
}

type NewsResponse struct {
	Items     []NewsItem `json:"items"`
	FetchedAt time.Time  `json:"fetched_at"`
	Source    string     `json:"source"`
	Cached    bool       `json:"cached"`
}

type LivePosition struct {
	Symbol       string  `json:"symbol"`
	Name         string  `json:"name"`
	Price        float64 `json:"price"`
	DayChangePct float64 `json:"day_change_pct"`
	ValueBase    float64 `json:"value_base"`
	WeightPct    float64 `json:"weight_pct"`
	Shares       float64 `json:"shares"`
}

type LiveSnapshot struct {
	ServerTime    time.Time        `json:"server_time"`
	LastSyncAt    *time.Time       `json:"last_sync_at"`
	Refreshing    bool             `json:"refreshing"`
	BaseCurrency  string           `json:"base_currency"`
	NetWorth      float64          `json:"net_worth"`
	DayChangeBase float64          `json:"day_change_base"`
	DayChangePct  float64          `json:"day_change_pct"`
	CashPct       float64          `json:"cash_pct"`
	MarketTape    []MarketTapeItem `json:"market_tape"`
	Positions     []LivePosition   `json:"positions"`
}

type PriceAlert struct {
	ID             int64                 `json:"id"`
	Symbol         string                `json:"symbol"`
	Condition      domain.AlertCondition `json:"condition"`
	Target         decimal.Decimal       `json:"target"`
	Note           string                `json:"note"`
	Status         domain.AlertStatus    `json:"status"`
	CreatedAt      time.Time             `json:"created_at"`
	TriggeredAt    *time.Time            `json:"triggered_at,omitempty"`
	TriggeredPrice *decimal.Decimal      `json:"triggered_price,omitempty"`
	LastPrice      *decimal.Decimal      `json:"last_price,omitempty"`
}

type CreatePriceAlertRequest struct {
	Symbol    string                `json:"symbol"`
	Condition domain.AlertCondition `json:"condition"`
	Target    decimal.Decimal       `json:"target"`
	Note      string                `json:"note"`
}

type SaveMonitorLayoutRequest struct {
	Name   string          `json:"name"`
	Config json.RawMessage `json:"config"`
}

type MonitorLayoutResponse struct {
	ID        int64           `json:"id"`
	Name      string          `json:"name"`
	Config    json.RawMessage `json:"config"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}

type CreatePaperOrderRequest struct {
	AccountID  int64            `json:"account_id"`
	Symbol     string           `json:"symbol"`
	Side       domain.OrderSide `json:"side"`
	OrderType  domain.OrderType `json:"order_type"`
	Quantity   decimal.Decimal  `json:"quantity"`
	LimitPrice *decimal.Decimal `json:"limit_price,omitempty"`
	Strategy   string           `json:"strategy,omitempty"`
	Notes      string           `json:"notes"`
}

type PostPaperDividendRequest struct {
	Symbol   string          `json:"symbol"`
	PerShare decimal.Decimal `json:"per_share"`
	Notes    string          `json:"notes,omitempty"`
}

type AgentChatRequest struct {
	SessionID string `json:"session_id"`
	Message   string `json:"message"`
}

type AgentStatusResponse struct {
	Available bool   `json:"available"`
	Version   string `json:"version"`
	Agent     string `json:"agent"`
	Mode      string `json:"mode"`
	WorkDir   string `json:"work_dir"`
	Error     string `json:"error,omitempty"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}
