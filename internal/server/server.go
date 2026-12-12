package server

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/JasonHonKL/Myrida/internal/api"
	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/JasonHonKL/Myrida/internal/market"
	"github.com/JasonHonKL/Myrida/internal/portfolio"
	"github.com/JasonHonKL/Myrida/internal/quant"
	"github.com/JasonHonKL/Myrida/internal/store"
	"github.com/shopspring/decimal"
)

var marketTapeSpecs = []struct {
	Symbol string
	Label  string
}{
	{"SPY", "S&P 500"},
	{"QQQ", "NASDAQ"},
	{"IWM", "RUSSELL"},
	{"GLD", "GOLD"},
	{"TLT", "20Y UST"},
	{"IBIT", "BTC ETF"},
}

type Config struct {
	Addr         string
	Version      string
	PollInterval time.Duration
	WebDir       string
	AgentBin     string
	AgentDir     string
}

type Server struct {
	store    *store.Store
	provider market.Provider
	cfg      Config

	mu              sync.RWMutex
	listenAddr      string
	activeRefreshes int
	offlineErr      string
	lastSyncAt      *time.Time
	customUniverse  []domain.TickerMatch
	inflightOHLCV   map[string]time.Time

	newsMu     sync.Mutex
	newsCache  map[string]newsCacheEntry
	newsClient *http.Client

	agentMu     sync.Mutex
	agentActive map[string]struct{}

	orderMu sync.Mutex

	httpSrv *http.Server
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

func New(st *store.Store, provider market.Provider, cfg Config) *Server {
	if cfg.Addr == "" {
		cfg.Addr = "127.0.0.1:7788"
	}
	if cfg.Version == "" {
		cfg.Version = "0.4.0"
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 60 * time.Second
	}
	return &Server{
		store:         st,
		provider:      provider,
		cfg:           cfg,
		listenAddr:    cfg.Addr,
		inflightOHLCV: make(map[string]time.Time),
		newsCache:     make(map[string]newsCacheEntry),
		newsClient: &http.Client{
			Timeout: 5 * time.Second,
		},
		agentActive: make(map[string]struct{}),
	}
}

func (s *Server) Addr() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.listenAddr
}

func (s *Server) BaseURL() string {
	return "http://" + s.Addr()
}

// Start binds the TCP listener, launches the background market sync daemon, and serves HTTP asynchronously.
func (s *Server) Start() error {
	ln, err := net.Listen("tcp", s.cfg.Addr)
	if err != nil {
		return err
	}
	return s.StartWithListener(ln)
}

func (s *Server) StartWithListener(ln net.Listener) error {
	s.mu.Lock()
	s.listenAddr = ln.Addr().String()
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.httpSrv = &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	s.mu.Unlock()

	s.wg.Add(2)
	go func() {
		defer s.wg.Done()
		s.backgroundLoop(ctx)
	}()
	go func() {
		defer s.wg.Done()
		_ = s.httpSrv.Serve(ln)
	}()
	return nil
}

func (s *Server) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	cancel := s.cancel
	srv := s.httpSrv
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	var err error
	if srv != nil {
		err = srv.Shutdown(ctx)
	}
	s.wg.Wait()
	return err
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	mux.HandleFunc("GET /api/v1/workspace", s.handleWorkspace)
	mux.HandleFunc("GET /api/v1/news", s.handleNews)
	mux.HandleFunc("GET /api/v1/stream", s.handleStream)
	mux.HandleFunc("GET /api/v1/orders", s.handleListOrders)
	mux.HandleFunc("POST /api/v1/orders", s.handleCreateOrder)
	mux.HandleFunc("POST /api/v1/orders/{id}/cancel", s.handleCancelOrder)
	mux.HandleFunc("POST /api/v1/orders/{id}/fill", s.handleFillOrder)
	mux.HandleFunc("GET /api/v1/orders/export.csv", s.handleExportOrdersCSV)
	mux.HandleFunc("GET /api/v1/monitor/layouts", s.handleListMonitorLayouts)
	mux.HandleFunc("POST /api/v1/monitor/layouts", s.handleSaveMonitorLayout)
	mux.HandleFunc("DELETE /api/v1/monitor/layouts/{id}", s.handleDeleteMonitorLayout)
	mux.HandleFunc("GET /api/v1/alerts", s.handleListPriceAlerts)
	mux.HandleFunc("POST /api/v1/alerts", s.handleCreatePriceAlert)
	mux.HandleFunc("DELETE /api/v1/alerts/{id}", s.handleDeletePriceAlert)
	mux.HandleFunc("POST /api/v1/alerts/{id}/rearm", s.handleRearmPriceAlert)
	mux.HandleFunc("GET /api/v1/paper/ledger", s.handleListPaperLedger)
	mux.HandleFunc("POST /api/v1/paper/dividends", s.handlePostPaperDividend)
	mux.HandleFunc("GET /api/v1/agent/status", s.handleAgentStatus)
	mux.HandleFunc("POST /api/v1/agent/chat", s.handleAgentChat)
	mux.HandleFunc("POST /api/v1/refresh", s.handleRefresh)
	mux.HandleFunc("POST /api/v1/settings", s.handleUpdateSettings)

	mux.HandleFunc("POST /api/v1/accounts", s.handleCreateAccount)
	mux.HandleFunc("PUT /api/v1/accounts/{id}", s.handleUpdateAccount)
	mux.HandleFunc("DELETE /api/v1/accounts/{id}", s.handleDeleteAccount)

	mux.HandleFunc("POST /api/v1/holdings", s.handleUpsertHolding)
	mux.HandleFunc("PUT /api/v1/holdings/{id}", s.handleUpdateHolding)
	mux.HandleFunc("DELETE /api/v1/holdings/{id}", s.handleDeleteHolding)

	mux.HandleFunc("POST /api/v1/watchlist/toggle", s.handleToggleWatchlist)
	mux.HandleFunc("GET /api/v1/tickers/search", s.handleSearchTickers)
	mux.HandleFunc("POST /api/v1/tickers/ensure", s.handleEnsureTicker)

	mux.HandleFunc("POST /api/v1/strategies", s.handleSaveStrategy)
	mux.HandleFunc("DELETE /api/v1/strategies/{id}", s.handleDeleteStrategy)

	mux.HandleFunc("POST /api/v1/onboarding/demo", s.handleSeedDemo)
	mux.HandleFunc("POST /api/v1/onboarding/reset", s.handleResetPortfolio)
	mux.HandleFunc("POST /api/v1/export", s.handleExport)
	mux.HandleFunc("GET /api/v1/export/risk.csv", s.handleExportRiskCSV)

	apiHandler := withCORS(mux)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
			apiHandler.ServeHTTP(w, r)
			return
		}
		if s.cfg.WebDir == "" || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			apiHandler.ServeHTTP(w, r)
			return
		}
		s.serveWeb(w, r)
	})
	return withGzip(withSecurityHeaders(handler))
}

// withCORS keeps the Vite dev server able to call the daemon while refusing
// arbitrary web origins. Same-origin production requests need no CORS headers.
func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
			w.Header().Add("Vary", "Origin")
			if isLocalOrigin(origin) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept, Authorization")
				w.Header().Set("Access-Control-Max-Age", "86400")
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isLocalOrigin(origin string) bool {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Scheme == "" || parsed.Hostname() == "" {
		return false
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasSuffix(host, ".localhost")
}

// serveWeb serves the built React terminal from WebDir and falls back to
// index.html so client-side workspaces survive a hard refresh.
func (s *Server) serveWeb(w http.ResponseWriter, r *http.Request) {
	root := s.cfg.WebDir
	clean := filepath.Clean("/" + r.URL.Path)
	target := filepath.Join(root, clean)
	if info, err := os.Stat(target); err == nil && !info.IsDir() {
		if strings.Contains(clean, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		http.ServeFile(w, r, target)
		return
	}
	indexPath := filepath.Join(root, "index.html")
	if _, err := os.Stat(indexPath); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, indexPath)
}

func (s *Server) backgroundLoop(ctx context.Context) {
	// Initial warm-up on server startup
	s.triggerAsyncSync(true, domain.DefaultScreeningSymbols[:14], domain.Range1Y)

	ticker := time.NewTicker(s.cfg.PollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.mu.RLock()
			busy := s.activeRefreshes > 0
			s.mu.RUnlock()
			if !busy {
				s.triggerAsyncSync(false, nil, domain.Range1Y)
			}
		}
	}
}

func (s *Server) triggerAsyncSync(includeHistory bool, extraSymbols []string, histRange domain.TimeRange) {
	if s.provider == nil {
		return
	}
	if histRange == "" || histRange == domain.Range1W || histRange == domain.Range1M {
		histRange = domain.Range1Y
	}

	s.mu.Lock()
	s.activeRefreshes++
	s.mu.Unlock()

	go func() {
		defer func() {
			s.mu.Lock()
			if s.activeRefreshes > 0 {
				s.activeRefreshes--
			}
			s.mu.Unlock()
		}()

		ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
		defer cancel()

		base := s.store.BaseCurrency()
		accts, _ := s.store.ListAccounts()
		holds, _ := s.store.ListHoldings()
		wl, _ := s.store.ListWatchlistMap()
		qm, _ := s.store.GetQuotesMap()

		quoteSyms := portfolio.RequiredMarketSymbols(base, accts, holds, qm)
		for _, sp := range marketTapeSpecs {
			quoteSyms = append(quoteSyms, sp.Symbol)
		}
		for sym := range wl {
			quoteSyms = append(quoteSyms, sym)
		}
		if alertSymbols, _ := s.store.ListArmedAlertSymbols(); len(alertSymbols) > 0 {
			quoteSyms = append(quoteSyms, alertSymbols...)
		}
		quoteSyms = append(quoteSyms, extraSymbols...)

		quotes, err := s.provider.FetchQuotes(ctx, quoteSyms)
		if len(quotes) > 0 {
			_ = s.store.UpsertQuotes(ctx, quotes)
		}

		// Follow-up FX check for any foreign-currency quotes discovered.
		if len(quotes) > 0 {
			qm2, _ := s.store.GetQuotesMap()
			follow := portfolio.RequiredMarketSymbols(base, accts, holds, qm2)
			var missingFX []string
			for _, sym := range follow {
				if _, ok := qm2[sym]; !ok && strings.HasSuffix(sym, "=X") {
					missingFX = append(missingFX, sym)
				}
			}
			if len(missingFX) > 0 {
				fxQ, _ := s.provider.FetchQuotes(ctx, missingFX)
				if len(fxQ) > 0 {
					_ = s.store.UpsertQuotes(ctx, fxQ)
					quotes = append(quotes, fxQ...)
				}
			}
		}

		s.fillWorkingOrders()
		s.evaluatePriceAlerts(quotes)

		if includeHistory {
			seen := make(map[string]struct{})
			var histSyms []string
			addH := func(sym string) {
				sym = strings.ToUpper(strings.TrimSpace(sym))
				if sym == "" || strings.HasSuffix(sym, "=X") {
					return
				}
				if _, ok := seen[sym]; !ok {
					seen[sym] = struct{}{}
					histSyms = append(histSyms, sym)
				}
			}
			addH("SPY") // Benchmark for Portfolio Beta!
			for _, h := range holds {
				addH(h.Symbol)
			}
			for _, sym := range extraSymbols {
				addH(sym)
			}

			if len(histSyms) > 0 {
				s.fetchOHLCVBatchSync(ctx, histSyms, histRange)
			}
		}

		s.recordTodaySnapshot()

		now := time.Now().UTC()
		s.mu.Lock()
		if err != nil && len(quotes) == 0 {
			s.offlineErr = err.Error()
		} else {
			s.offlineErr = ""
			s.lastSyncAt = &now
		}
		s.mu.Unlock()
	}()
}

func (s *Server) fetchOHLCVBatchSync(ctx context.Context, symbols []string, tr domain.TimeRange) {
	if s.provider == nil || len(symbols) == 0 {
		return
	}
	sem := make(chan struct{}, 5)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var quotes []domain.Quote
	var ptsAll []domain.HistoricalPrice

	for _, sym := range symbols {
		wg.Add(1)
		go func(tkr string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			pts, q, err := s.provider.FetchHistory(ctx, tkr, tr)
			if err != nil {
				return
			}
			mu.Lock()
			if q != nil && q.Price.IsPositive() {
				quotes = append(quotes, *q)
			}
			if len(pts) > 0 {
				ptsAll = append(ptsAll, pts...)
			}
			mu.Unlock()
		}(sym)
	}
	wg.Wait()

	if len(quotes) > 0 {
		_ = s.store.UpsertQuotes(ctx, quotes)
	}
	if len(ptsAll) > 0 {
		_ = s.store.UpsertPriceHistory(ctx, ptsAll)
	}
}

func (s *Server) ensureAsyncOHLCV(symbols []string, tr domain.TimeRange, minBars int) {
	if s.provider == nil || len(symbols) == 0 {
		return
	}
	now := time.Now()
	var toFetch []string

	s.mu.Lock()
	for _, raw := range symbols {
		sym := strings.ToUpper(strings.TrimSpace(raw))
		if sym == "" || strings.HasSuffix(sym, "=X") {
			continue
		}
		key := sym + ":" + string(tr)
		if last, ok := s.inflightOHLCV[key]; ok && now.Sub(last) < 25*time.Second {
			continue
		}
		s.inflightOHLCV[key] = now
		toFetch = append(toFetch, sym)
	}
	if len(toFetch) > 0 {
		s.activeRefreshes++
	}
	s.mu.Unlock()

	if len(toFetch) == 0 {
		return
	}
	_ = minBars

	go func() {
		defer func() {
			s.mu.Lock()
			if s.activeRefreshes > 0 {
				s.activeRefreshes--
			}
			s.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		s.fetchOHLCVBatchSync(ctx, toFetch, tr)
	}()
}

func (s *Server) recordTodaySnapshot() {
	accts, _ := s.store.ListAccounts()
	if len(accts) == 0 {
		return
	}
	base := s.store.BaseCurrency()
	holds, _ := s.store.ListHoldings()
	qm, _ := s.store.GetQuotesMap()
	sum := portfolio.ComputeSummary(base, 0, accts, holds, qm)
	snap := portfolio.BuildSnapshot(time.Now().Format("2006-01-02"), sum)
	_ = s.store.UpsertSnapshot(snap)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, api.HealthResponse{
		Status:       "ok",
		Version:      s.cfg.Version,
		DBPath:       s.store.Path(),
		BaseCurrency: s.store.BaseCurrency(),
		ServerTime:   time.Now().UTC(),
	})
}

func (s *Server) handleWorkspace(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filterAcctID, _ := strconv.ParseInt(q.Get("filter_account_id"), 10, 64)
	tr := domain.TimeRange(q.Get("range"))
	if tr == "" {
		tr = domain.Range1M
	}
	discoverCat := q.Get("discover_cat")
	if discoverCat == "" {
		discoverCat = domain.CatAll
	}
	discoverSort := quant.SortField(q.Get("discover_sort"))
	if discoverSort == "" {
		discoverSort = quant.SortByScore
	}
	stratID, _ := strconv.ParseInt(q.Get("strategy_id"), 10, 64)
	btSymbol := strings.ToUpper(strings.TrimSpace(q.Get("bt_symbol")))
	if btSymbol == "" {
		btSymbol = "NVDA"
	}
	btRange := domain.TimeRange(q.Get("bt_range"))
	if btRange == "" {
		btRange = domain.Range1Y
	}
	quoteSymbol := strings.ToUpper(strings.TrimSpace(q.Get("quote_symbol")))
	if quoteSymbol == "" {
		quoteSymbol = btSymbol
	}
	quoteRange := domain.TimeRange(q.Get("quote_range"))
	if quoteRange == "" {
		quoteRange = domain.Range1Y
	}

	base := s.store.BaseCurrency()
	theme, _ := s.store.GetSetting(store.SettingTheme, "tokyo_night")
	weightMode, _ := s.store.GetSetting(store.SettingWeightMode, "net_worth")
	chartStyle, _ := s.store.GetSetting(store.SettingChartStyle, "braille")
	onboardedStr, _ := s.store.GetSetting(store.SettingOnboarded, "0")

	accounts, _ := s.store.ListAccounts()
	holdings, _ := s.store.ListHoldings()
	watchlist, _ := s.store.ListWatchlistMap()
	strategies, _ := s.store.ListStrategies()
	quotes, _ := s.store.GetQuotesMap()
	priceAlerts, _ := s.store.ListPriceAlerts()

	if len(accounts) > 0 && onboardedStr != "1" {
		_ = s.store.SetSetting(store.SettingOnboarded, "1")
		onboardedStr = "1"
	}

	// Verify filterAcctID exists.
	if filterAcctID > 0 {
		found := false
		for _, a := range accounts {
			if a.ID == filterAcctID {
				found = true
				break
			}
		}
		if !found {
			filterAcctID = 0
		}
	}

	// Pick active strategy
	var activeStrat domain.QuantStrategy
	if len(strategies) > 0 {
		activeStrat = strategies[0]
		for _, st := range strategies {
			if st.ID == stratID {
				activeStrat = st
				break
			}
		}
	} else {
		activeStrat = domain.DefaultQuantStrategies()[0]
	}

	globalSummary := portfolio.ComputeSummary(base, 0, accounts, holdings, quotes)
	scopedSummary := globalSummary
	if filterAcctID > 0 {
		scopedSummary = portfolio.ComputeSummary(base, filterAcctID, accounts, holdings, quotes)
	}

	// Market Pulse Tape
	tape := buildMarketTape(quotes)

	// Build full universe items
	universeItems := s.filteredUniverseItems(discoverCat, watchlist, holdings)

	// Load OHLCV map for holdings, SPY, screener universe, btSymbol, quoteSymbol
	symSet := map[string]struct{}{
		"SPY":       {},
		btSymbol:    {},
		quoteSymbol: {},
	}
	var holdSyms []string
	for _, h := range holdings {
		sym := strings.ToUpper(strings.TrimSpace(h.Symbol))
		symSet[sym] = struct{}{}
		holdSyms = append(holdSyms, sym)
	}
	for _, u := range universeItems {
		symSet[strings.ToUpper(u.Symbol)] = struct{}{}
	}
	allSyms := make([]string, 0, len(symSet))
	for sym := range symSet {
		if sym != "" {
			allSyms = append(allSyms, sym)
		}
	}

	historyMap, _ := s.store.GetPriceHistoryMap(holdSyms, "")
	ohlcvMap, _ := s.store.GetOHLCVMap(allSyms, "")
	snapshots, _ := s.store.ListSnapshots(base)

	now := time.Now()
	globalHist := portfolio.BuildHistorySeries(now, tr, 0, globalSummary, accounts, holdings, quotes, historyMap, snapshots)
	scopedHist := globalHist
	if filterAcctID > 0 {
		scopedHist = portfolio.BuildHistorySeries(now, tr, filterAcctID, scopedSummary, accounts, holdings, quotes, historyMap, snapshots)
	}

	// Holding sparklines
	sparklines := make(map[string]string, len(holdSyms))
	for _, sym := range holdSyms {
		if bars := ohlcvMap[sym]; len(bars) >= 4 {
			sparklines[sym] = quant.BuildSparkline(quant.ExtractSeries(bars, "close"), 12)
		}
	}

	// Portfolio Risk Engine
	riskMetrics := quant.ComputePortfolioRisk(globalSummary, ohlcvMap)
	riskAnalytics := quant.ComputeRiskAnalytics(globalSummary, ohlcvMap)
	riskAnalytics.FactorPnL = quant.ComputeFactorPnL(
		riskAnalytics,
		factorDayReturns(quotes),
		globalSummary.DayChangePct.InexactFloat64(),
		globalSummary.DayChangeBase.InexactFloat64(),
		globalSummary.TotalNetWorth.InexactFloat64(),
	)

	// Screener rows + trigger lazy background warm-up for missing screener bars
	var missing1Y []string
	for _, u := range universeItems {
		if len(ohlcvMap[u.Symbol]) < 20 {
			missing1Y = append(missing1Y, u.Symbol)
		}
	}
	if len(missing1Y) > 0 {
		s.ensureAsyncOHLCV(missing1Y, domain.Range1Y, 20)
	}
	screenerRows := quant.ScreenUniverse(universeItems, watchlist, quotes, ohlcvMap, activeStrat, discoverSort)

	// Backtest calculation + lazy warm-up if multi-year bars missing
	btMinDate := rangeMinDate(btRange)
	btBars := filterBarsSince(ohlcvMap[btSymbol], btMinDate)
	needBtBars := expectedMinBars(btRange)
	if len(btBars) < needBtBars {
		s.ensureAsyncOHLCV([]string{btSymbol}, btRange, needBtBars)
	}
	var btResPtr *quant.BacktestResult
	var btErrStr string
	var quantSessPtr *quant.QuantSessionReport
	if len(btBars) >= 5 {
		res, err := quant.RunBacktest(btSymbol, btRange, activeStrat, btBars)
		if err != nil {
			btErrStr = err.Error()
		} else {
			btResPtr = &res
			if q.Get("include_quant_session") == "1" {
				filteredUniverse := make(map[string][]domain.OHLCVBar, len(ohlcvMap))
				for sym, bars := range ohlcvMap {
					filteredUniverse[sym] = filterBarsSince(bars, btMinDate)
				}
				sess := quant.RunQuantSession(btSymbol, btRange, activeStrat, btBars, btResPtr, filteredUniverse)
				quantSessPtr = &sess
			}
		}
	}

	// Security Deep-Dive (<DES>) + lazy warm-up
	needQuoteBars := expectedMinBars(quoteRange)
	if len(ohlcvMap[quoteSymbol]) < maxInt(180, needQuoteBars) {
		fetchR := quoteRange
		if fetchR == domain.Range1W || fetchR == domain.Range1M {
			fetchR = domain.Range1Y
		}
		s.ensureAsyncOHLCV([]string{quoteSymbol}, fetchR, needQuoteBars)
	}
	var qPtr *domain.Quote
	if qFound, ok := quotes[quoteSymbol]; ok {
		qCopy := qFound
		qPtr = &qCopy
	}
	_, isWatched := watchlist[quoteSymbol]
	secDetail := quant.BuildSecurityDeepDive(quoteSymbol, quoteRange, qPtr, ohlcvMap[quoteSymbol], strategies, isWatched)

	s.mu.RLock()
	refreshing := s.activeRefreshes > 0
	offlineErr := s.offlineErr
	lastSync := s.lastSyncAt
	addr := s.listenAddr
	s.mu.RUnlock()

	if lastSync == nil && globalSummary.LastQuoteTime != nil {
		lastSync = globalSummary.LastQuoteTime
	}

	writeJSON(w, http.StatusOK, api.WorkspaceResponse{
		Version:           s.cfg.Version,
		ServerAddr:        addr,
		DBPath:            s.store.Path(),
		BaseCurrency:      base,
		Theme:             theme,
		WeightMode:        weightMode,
		ChartStyle:        chartStyle,
		Onboarded:         onboardedStr == "1",
		Refreshing:        refreshing,
		OfflineErr:        offlineErr,
		LastSyncAt:        lastSync,
		MarketTape:        tape,
		Accounts:          accounts,
		Holdings:          holdings,
		Watchlist:         watchlist,
		Strategies:        strategies,
		ActiveStrategyID:  activeStrat.ID,
		GlobalSummary:     globalSummary,
		ScopedSummary:     scopedSummary,
		GlobalHistory:     globalHist,
		ScopedHistory:     scopedHist,
		PortfolioRisk:     riskMetrics,
		RiskAnalytics:     riskAnalytics,
		HoldingSparklines: sparklines,
		ScreenerRows:      screenerRows,
		Backtest:          btResPtr,
		BacktestErr:       btErrStr,
		QuantSession:      quantSessPtr,
		SecurityDetail:    &secDetail,
		PriceAlerts:       s.alertResponses(priceAlerts, quotes),
	})
}

func (s *Server) filteredUniverseItems(cat string, watchlist map[string]domain.WatchlistItem, holdings []domain.Holding) []domain.TickerMatch {
	s.mu.RLock()
	custom := append([]domain.TickerMatch(nil), s.customUniverse...)
	s.mu.RUnlock()

	seen := make(map[string]struct{})
	var all []domain.TickerMatch
	for _, it := range domain.CuratedUniverse {
		seen[it.Symbol] = struct{}{}
		all = append(all, it)
	}
	for _, it := range custom {
		if _, ok := seen[it.Symbol]; !ok {
			seen[it.Symbol] = struct{}{}
			all = append(all, it)
		}
	}
	for sym, w := range watchlist {
		if _, ok := seen[sym]; !ok {
			seen[sym] = struct{}{}
			all = append(all, domain.TickerMatch{Symbol: sym, Name: w.Name, Type: "EQUITY", Category: domain.CatWatchlist})
		}
	}
	for _, h := range holdings {
		sym := strings.ToUpper(strings.TrimSpace(h.Symbol))
		if _, ok := seen[sym]; !ok {
			seen[sym] = struct{}{}
			all = append(all, domain.TickerMatch{Symbol: sym, Name: sym, Type: "EQUITY", Category: "Portfolio"})
		}
	}

	if cat == "" || cat == domain.CatAll {
		return all
	}
	var out []domain.TickerMatch
	for _, it := range all {
		if cat == domain.CatWatchlist {
			if _, ok := watchlist[it.Symbol]; ok {
				out = append(out, it)
			}
			continue
		}
		if strings.EqualFold(it.Category, cat) {
			out = append(out, it)
		}
	}
	return out
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	var req api.RefreshRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	s.triggerAsyncSync(req.IncludeHistory, req.ExtraSymbols, req.HistoryRange)
	writeJSON(w, http.StatusOK, map[string]string{"status": "refresh_queued"})
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var req api.UpdateSettingsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	needSync := false
	if req.BaseCurrency != nil {
		if err := s.store.SetBaseCurrency(*req.BaseCurrency); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		needSync = true
	}
	if req.Theme != nil {
		_ = s.store.SetSetting(store.SettingTheme, *req.Theme)
	}
	if req.WeightMode != nil {
		_ = s.store.SetSetting(store.SettingWeightMode, *req.WeightMode)
	}
	if req.ChartStyle != nil {
		_ = s.store.SetSetting(store.SettingChartStyle, *req.ChartStyle)
	}
	if req.Onboarded != nil {
		val := "0"
		if *req.Onboarded {
			val = "1"
		}
		_ = s.store.SetSetting(store.SettingOnboarded, val)
	}
	if needSync {
		s.triggerAsyncSync(false, nil, domain.Range1Y)
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleCreateAccount(w http.ResponseWriter, r *http.Request) {
	var req api.CreateAccountRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	acct, err := s.store.CreateAccount(req.Name, req.Type, req.Currency, req.CashBalance)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	_ = s.store.SetSetting(store.SettingOnboarded, "1")
	s.recordTodaySnapshot()
	s.triggerAsyncSync(false, nil, domain.Range1Y)
	writeJSON(w, http.StatusCreated, acct)
}

func (s *Server) handleUpdateAccount(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid account id"))
		return
	}
	var req api.UpdateAccountRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.UpdateAccount(id, req.Name, req.Currency, req.CashBalance); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.recordTodaySnapshot()
	s.triggerAsyncSync(false, nil, domain.Range1Y)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleDeleteAccount(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid account id"))
		return
	}
	if err := s.store.DeleteAccount(id); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.recordTodaySnapshot()
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleUpsertHolding(w http.ResponseWriter, r *http.Request) {
	var req api.UpsertHoldingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	saved, err := s.store.AddOrMergeHolding(req.AccountID, req.Symbol, req.Shares, req.AvgCost)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.recordTodaySnapshot()
	s.triggerAsyncSync(true, []string{saved.Symbol}, domain.Range1Y)
	writeJSON(w, http.StatusCreated, saved)
}

func (s *Server) handleUpdateHolding(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid holding id"))
		return
	}
	var req api.UpdateHoldingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.UpdateHolding(id, req.Shares, req.AvgCost); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.recordTodaySnapshot()
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleDeleteHolding(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid holding id"))
		return
	}
	if err := s.store.DeleteHolding(id); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.recordTodaySnapshot()
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleToggleWatchlist(w http.ResponseWriter, r *http.Request) {
	var req api.ToggleWatchlistRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	added, err := s.store.ToggleWatchlist(req.Symbol, req.Name)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	sym := strings.ToUpper(strings.TrimSpace(req.Symbol))
	if added {
		s.triggerAsyncSync(true, []string{sym}, domain.Range1Y)
	}
	writeJSON(w, http.StatusOK, api.ToggleWatchlistResponse{Symbol: sym, Added: added})
}

func (s *Server) handleSearchTickers(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if s.provider == nil {
		writeJSON(w, http.StatusOK, domain.SearchLocalCatalog(q, 8))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	matches, _ := s.provider.SearchTickers(ctx, q)
	if len(matches) == 0 {
		matches = domain.SearchLocalCatalog(q, 8)
	}
	writeJSON(w, http.StatusOK, matches)
}

func (s *Server) handleEnsureTicker(w http.ResponseWriter, r *http.Request) {
	var req api.EnsureTickerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	sym := strings.ToUpper(strings.TrimSpace(req.Symbol))
	if sym == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("symbol is required"))
		return
	}
	cat := req.Category
	if cat == "" {
		cat = "Search"
	}
	s.mu.Lock()
	exists := false
	for _, it := range s.customUniverse {
		if strings.EqualFold(it.Symbol, sym) {
			exists = true
			break
		}
	}
	if !exists {
		s.customUniverse = append(s.customUniverse, domain.TickerMatch{
			Symbol:   sym,
			Name:     req.Name,
			Type:     "EQUITY",
			Category: cat,
		})
	}
	s.mu.Unlock()

	tr := req.Range
	if tr == "" {
		tr = domain.Range1Y
	}
	s.triggerAsyncSync(true, []string{sym}, tr)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "symbol": sym})
}

func (s *Server) handleSaveStrategy(w http.ResponseWriter, r *http.Request) {
	var req domain.QuantStrategy
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := quant.ValidateRule(req.EntryRule); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("Entry Rule DSL: %w", err))
		return
	}
	if err := quant.ValidateRule(req.ExitRule); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("Exit Rule DSL: %w", err))
		return
	}
	saved, err := s.store.SaveStrategy(req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteStrategy(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid strategy id"))
		return
	}
	if err := s.store.DeleteStrategy(id); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleResetPortfolio(w http.ResponseWriter, _ *http.Request) {
	if err := s.store.ResetPortfolioData(); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	_ = s.store.SetSetting(store.SettingOnboarded, "1")
	writeJSON(w, http.StatusOK, map[string]string{"status": "reset_complete"})
}

func (s *Server) handleSeedDemo(w http.ResponseWriter, r *http.Request) {
	_ = s.store.ResetPortfolioData()

	ibkr, err := s.store.CreateAccount("IBKR Pro", domain.AccountBroker, "USD", decimal.RequireFromString("14250.00"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	fid, err := s.store.CreateAccount("Fidelity", domain.AccountBroker, "USD", decimal.RequireFromString("4850.00"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	_, _ = s.store.CreateAccount("Chase Checking", domain.AccountBank, "USD", decimal.RequireFromString("22400.00"))
	_, _ = s.store.CreateAccount("HSBC Multi-Ccy", domain.AccountBank, "HKD", decimal.RequireFromString("93600.00"))

	addLot := func(acctID int64, sym, shares, cost string) {
		c := decimal.RequireFromString(cost)
		_, _ = s.store.AddOrMergeHolding(acctID, sym, decimal.RequireFromString(shares), &c)
	}
	addLot(ibkr.ID, "NVDA", "65", "108.50")
	addLot(ibkr.ID, "VOO", "95.5", "492.00")
	addLot(ibkr.ID, "MSFT", "32", "405.00")
	addLot(ibkr.ID, "GLD", "45", "228.00")
	addLot(fid.ID, "AAPL", "55", "214.00")
	addLot(fid.ID, "QQQ", "28.5", "478.00")

	// Seed baseline quotes & 260-bar OHLCV fallback ONLY for uncached tickers so offline demo tours render 100% charts immediately,
	// then fire real Yahoo Finance sync to replace with live market prices!
	s.seedBaselineMarketDataIfMissing(r.Context())
	_ = s.store.SetSetting(store.SettingOnboarded, "1")
	s.recordTodaySnapshot()
	s.triggerAsyncSync(true, []string{"NVDA", "VOO", "MSFT", "GLD", "AAPL", "QQQ", "SPY", "IWM", "TLT", "IBIT", "SMH", "PLTR", "AVGO"}, domain.Range1Y)

	writeJSON(w, http.StatusOK, map[string]string{"status": "demo_loaded"})
}

func (s *Server) seedBaselineMarketDataIfMissing(ctx context.Context) {
	existingQuotes, _ := s.store.GetQuotesMap()
	seeds := []struct {
		sym   string
		name  string
		price float64
		prev  float64
		drift float64
		vol   float64
	}{
		{"HKDUSD=X", "HKD/USD", 0.1282, 0.1282, 0, 0},
		{"SPY", "SPDR S&P 500 ETF", 598.40, 594.80, 0.09, 3.8},
		{"VOO", "Vanguard S&P 500 ETF", 549.20, 545.90, 0.09, 3.5},
		{"QQQ", "Invesco QQQ Trust", 524.60, 519.40, 0.11, 4.9},
		{"IWM", "iShares Russell 2000", 236.80, 235.10, 0.06, 3.2},
		{"GLD", "SPDR Gold Shares", 248.30, 246.90, 0.07, 2.1},
		{"TLT", "iShares 20+ Yr Treasury", 93.40, 93.85, -0.01, 1.4},
		{"IBIT", "iShares Bitcoin Trust", 56.90, 55.20, 0.14, 3.1},
		{"NVDA", "NVIDIA Corporation", 139.80, 136.10, 0.18, 5.8},
		{"MSFT", "Microsoft Corporation", 446.50, 443.10, 0.08, 4.2},
		{"AAPL", "Apple Inc.", 243.20, 241.50, 0.08, 3.4},
		{"AVGO", "Broadcom Inc.", 184.40, 180.20, 0.15, 5.1},
		{"SMH", "VanEck Semiconductor ETF", 254.10, 249.80, 0.13, 4.8},
		{"PLTR", "Palantir Technologies", 71.40, 69.10, 0.19, 3.9},
		{"AMZN", "Amazon.com Inc.", 224.80, 222.30, 0.11, 3.9},
		{"META", "Meta Platforms Inc.", 618.50, 612.00, 0.14, 6.5},
	}

	var toQuote []domain.Quote
	now := time.Now().UTC()
	for _, sd := range seeds {
		if _, ok := existingQuotes[sd.sym]; !ok {
			toQuote = append(toQuote, domain.Quote{
				Symbol:    sd.sym,
				Name:      sd.name,
				Price:     decimal.NewFromFloat(sd.price).Round(4),
				PrevClose: decimal.NewFromFloat(sd.prev).Round(4),
				Currency:  "USD",
				FetchedAt: now,
			})
		}
		if strings.HasSuffix(sd.sym, "=X") {
			continue
		}
		bars, _ := s.store.GetOHLCVBars(sd.sym, "")
		if len(bars) >= 30 {
			continue
		}
		// Generate smooth 260-day baseline OHLCV ending at sd.price so indicators, candlesticks, and risk work offline immediately.
		n := 260
		pts := make([]domain.HistoricalPrice, n)
		startPx := sd.price / (1.0 + sd.drift*1.4)
		for i := 0; i < n; i++ {
			prog := float64(i) / float64(n-1)
			wave := math.Sin(float64(i)/9.5+float64(len(sd.sym)))*sd.vol + math.Cos(float64(i)/21.0)*sd.vol*0.8
			cls := math.Max(5.0, startPx+(sd.price-startPx)*prog+wave*(1.0-0.15*prog))
			if i == n-1 {
				cls = sd.price
			} else if i == n-2 {
				cls = sd.prev
			}
			op := cls - 0.35*math.Sin(float64(i))
			hi := math.Max(op, cls) + math.Abs(sd.vol)*0.32
			lo := math.Min(op, cls) - math.Abs(sd.vol)*0.32
			d := now.AddDate(0, 0, -(n - 1 - i)).Format("2006-01-02")
			pts[i] = domain.HistoricalPrice{
				Symbol:     sd.sym,
				Date:       d,
				OpenPrice:  op,
				HighPrice:  hi,
				LowPrice:   lo,
				ClosePrice: decimal.NewFromFloat(cls).Round(2),
				Volume:     2_400_000 + float64((i%9)*310_000),
			}
		}
		_ = s.store.UpsertPriceHistory(ctx, pts)
	}
	if len(toQuote) > 0 {
		_ = s.store.UpsertQuotes(ctx, toQuote)
	}
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	var req api.ExportRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.BtSymbol == "" {
		req.BtSymbol = "NVDA"
	}
	if req.BtRange == "" {
		req.BtRange = domain.Range1Y
	}

	exportDir := filepath.Join(filepath.Dir(s.store.Path()), "exports")
	if s.store.Path() == ":memory:" {
		exportDir = os.TempDir()
	}
	if err := os.MkdirAll(exportDir, 0o755); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	ts := time.Now().Format("20060102_150405")
	csvPath := filepath.Join(exportDir, fmt.Sprintf("portfolio_%s.csv", ts))
	jsonPath := filepath.Join(exportDir, fmt.Sprintf("tearsheet_%s_%s.json", strings.ToLower(req.BtSymbol), ts))

	base := s.store.BaseCurrency()
	accts, _ := s.store.ListAccounts()
	holds, _ := s.store.ListHoldings()
	quotes, _ := s.store.GetQuotesMap()
	sum := portfolio.ComputeSummary(base, 0, accts, holds, quotes)

	// 1. Write Portfolio CSV
	cf, err := os.Create(csvPath)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	cw := csv.NewWriter(cf)
	_ = cw.Write([]string{"Symbol", "Account", "Shares", "AvgCost", "LatestPrice", "Value_" + base, "NetWorthPct", "InvestedPct", "DayChangePct", "UnrealizedPL_" + base})
	for _, h := range sum.Holdings {
		avgStr := ""
		if h.AvgCost != nil {
			avgStr = h.AvgCost.StringFixed(4)
		}
		plStr := ""
		if h.UnrealizedPL != nil {
			plStr = h.UnrealizedPL.StringFixed(2)
		}
		_ = cw.Write([]string{
			h.Symbol,
			h.AccountName,
			h.Shares.String(),
			avgStr,
			h.LatestPrice.StringFixed(4),
			h.ValueBase.StringFixed(2),
			h.WeightNetWorth.StringFixed(2),
			h.WeightInvested.StringFixed(2),
			h.DayChangePct.StringFixed(2),
			plStr,
		})
	}
	cw.Flush()
	_ = cf.Close()

	// 2. Write Backtest & Risk Tearsheet JSON
	strategies, _ := s.store.ListStrategies()
	var strat domain.QuantStrategy
	if len(strategies) > 0 {
		strat = strategies[0]
		for _, st := range strategies {
			if st.ID == req.StrategyID {
				strat = st
				break
			}
		}
	} else {
		strat = domain.DefaultQuantStrategies()[0]
	}
	bars, _ := s.store.GetOHLCVBars(req.BtSymbol, rangeMinDate(req.BtRange))
	var btPtr *quant.BacktestResult
	if len(bars) >= 5 {
		if bt, err := quant.RunBacktest(req.BtSymbol, req.BtRange, strat, bars); err == nil {
			btPtr = &bt
		}
	}
	payload := map[string]any{
		"exported_at":    time.Now().UTC(),
		"base_currency":  base,
		"net_worth":      sum.TotalNetWorth,
		"total_cash":     sum.TotalCash,
		"total_invested": sum.TotalInvested,
		"backtest":       btPtr,
	}
	rawJSON, _ := json.MarshalIndent(payload, "", "  ")
	if err := os.WriteFile(jsonPath, rawJSON, 0o644); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	writeJSON(w, http.StatusOK, api.ExportResponse{
		PortfolioCSVPath:  csvPath,
		TearsheetJSONPath: jsonPath,
	})
}

func rangeMinDate(tr domain.TimeRange) string {
	now := time.Now().UTC()
	switch tr {
	case domain.Range2Y:
		return now.AddDate(-2, 0, 0).Format("2006-01-02")
	case domain.Range5Y, domain.RangeAll:
		return now.AddDate(-5, 0, 0).Format("2006-01-02")
	default:
		return now.AddDate(-1, 0, 0).Format("2006-01-02")
	}
}

func expectedMinBars(tr domain.TimeRange) int {
	switch tr {
	case domain.Range2Y:
		return 400
	case domain.Range5Y, domain.RangeAll:
		return 900
	default:
		return 180
	}
}

func filterBarsSince(bars []domain.OHLCVBar, minDate string) []domain.OHLCVBar {
	if minDate == "" || len(bars) == 0 {
		return bars
	}
	for i, b := range bars {
		if b.Date >= minDate {
			return bars[i:]
		}
	}
	return nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, api.ErrorResponse{Error: err.Error()})
}
