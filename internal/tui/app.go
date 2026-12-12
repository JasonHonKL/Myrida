package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/JasonHonKL/Myrida/internal/api"
	"github.com/JasonHonKL/Myrida/internal/client"
	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/JasonHonKL/Myrida/internal/quant"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
	"github.com/shopspring/decimal"
)

const (
	tabOverview  = 0
	tabPortfolio = 1
	tabDiscover  = 2
	tabBacktest  = 3
	tabQuote     = 4
	tabNews      = 5
	tabInbox     = 6
	tabRisk      = 7
	tabBlotter   = 8
	totalTabs    = 9
)

type pollTickMsg time.Time

type sseLiveMsg api.LiveSnapshot

type workspaceLoadedMsg struct {
	seq        uint64
	isMutation bool
	ws         api.WorkspaceResponse
	err        error
	statusNote string
}

type newsLoadedMsg struct {
	resp api.NewsResponse
	err  error
}

type blotterLoadedMsg struct {
	orders []domain.PaperOrder
	ledger []domain.PaperLedgerEntry
	err    error
}

type strategySavedMsg struct {
	saved domain.QuantStrategy
	ws    api.WorkspaceResponse
	err   error
}

type exportDoneMsg struct {
	res api.ExportResponse
	err error
}

type accountNavItem struct {
	accountID int64
	val       *domain.AccountValuation
}

type tabHitRegion struct {
	tabIdx int
	startX int
	endX   int
}

type AppModel struct {
	client *client.Client
	ws     api.WorkspaceResponse

	sseCh        chan api.LiveSnapshot
	sseConnected bool
	reqSeq       uint64
	appliedSeq   uint64

	themeID string
	styles  Styles

	width  int
	height int

	activeTab       int
	portfolioFocus  int
	weightMode      string
	chartStyle      string
	quoteChartMode  string // "candle" | "braille" | "arc"
	privacy         bool
	timeRange       domain.TimeRange
	filterAccountID int64
	initialSynced   bool
	onboardingShown bool
	tabRegions      []tabHitRegion

	accountItems  []accountNavItem
	accountCursor int
	accountScroll int

	holdingCursor int
	holdingScroll int

	discoverCatIdx  int
	discoverSortIdx int
	discoverCursor  int
	discoverScroll  int

	// Renaissance Quant Lab state
	quantModeIdx  int // 0=Tearsheet, 1=Monthly&MC, 2=5x5ParamSweep, 3=CrossSection
	strategyIdx   int
	strategyID    int64
	btSymbol      string
	btRange       domain.TimeRange
	btTradeCursor int
	btTradeScroll int
	csCursor      int
	csScroll      int

	// Quote <DES> state
	quoteSymbol string
	quoteRange  domain.TimeRange

	// News <TOP> state
	newsItems   []api.NewsItem
	newsFetched bool
	newsLoading bool
	newsTabIdx  int
	newsCursor  int
	newsScroll  int

	// Desk Mail <MSG> state
	mailFolderIdx int
	mailCursor    int
	mailScroll    int
	mailRead      map[string]bool
	sentMails     []deskMailItem

	// Risk Cockpit <RSK> state
	riskSortIdx int
	riskCursor  int
	riskScroll  int

	// Paper Blotter <OMS> state
	paperOrders    []domain.PaperOrder
	paperLedger    []domain.PaperLedgerEntry
	blotterFetched bool
	orderCursor    int
	orderScroll    int

	connErr   string
	statusMsg string
	statusAt  time.Time

	modal modalState
}

func NewAppModel(cl *client.Client) *AppModel {
	m := &AppModel{
		client:         cl,
		sseCh:          make(chan api.LiveSnapshot, 8),
		themeID:        "bloomberg",
		styles:         NewStyles("bloomberg"),
		width:          132,
		height:         38,
		activeTab:      tabOverview,
		portfolioFocus: portFocusHoldings,
		weightMode:     "net_worth",
		chartStyle:     "braille",
		quoteChartMode: "candle",
		timeRange:      domain.Range1M,
		btSymbol:       "NVDA",
		btRange:        domain.Range1Y,
		quoteSymbol:    "NVDA",
		quoteRange:     domain.Range1Y,
		mailRead:       make(map[string]bool),
		ws: api.WorkspaceResponse{
			BaseCurrency: "USD",
			Watchlist:    make(map[string]domain.WatchlistItem),
		},
	}

	// Only hydrate synchronously for zero-latency in-memory test handlers;
	// over real TCP sockets, Init() loads asynchronously so frame 0 renders in <1ms!
	if cl != nil && !cl.SupportsSSE() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if ws, err := cl.GetWorkspace(ctx, m.buildQuery()); err == nil {
			m.applyWorkspaceResponse(ws)
		}
	}
	return m
}

func (m *AppModel) Init() tea.Cmd {
	cmds := []tea.Cmd{
		m.fetchWorkspaceCmd(),
		m.fetchNewsCmd(false),
		m.fetchBlotterCmd(),
		m.schedulePollCmd(),
	}
	if m.client != nil && m.client.SupportsSSE() {
		m.startSSEBackgroundLoop()
		cmds = append(cmds, m.waitForSSECmd())
	}
	return tea.Batch(cmds...)
}

func (m *AppModel) startSSEBackgroundLoop() {
	cl := m.client
	ch := m.sseCh
	go func() {
		for {
			ctx, cancel := context.WithCancel(context.Background())
			_ = cl.SubscribeSSE(ctx, func(snap api.LiveSnapshot) {
				select {
				case ch <- snap:
				default:
				}
			})
			cancel()
			time.Sleep(3 * time.Second)
		}
	}()
}

func (m *AppModel) waitForSSECmd() tea.Cmd {
	ch := m.sseCh
	return func() tea.Msg {
		snap, ok := <-ch
		if !ok {
			return nil
		}
		return sseLiveMsg(snap)
	}
}

func (m *AppModel) schedulePollCmd() tea.Cmd {
	interval := 8 * time.Second
	if m.ws.Refreshing {
		interval = 1100 * time.Millisecond
	}
	return tea.Tick(interval, func(t time.Time) tea.Msg {
		return pollTickMsg(t)
	})
}

func (m *AppModel) nextSeq() uint64 {
	m.reqSeq++
	return m.reqSeq
}

func (m *AppModel) buildQuery() api.WorkspaceQuery {
	cat := domain.UniverseCategories[clampInt(m.discoverCatIdx, 0, len(domain.UniverseCategories)-1)]
	sortBy := quant.AllSortFields[clampInt(m.discoverSortIdx, 0, len(quant.AllSortFields)-1)]
	return api.WorkspaceQuery{
		FilterAccountID:     m.filterAccountID,
		TimeRange:           m.timeRange,
		DiscoverCat:         cat,
		DiscoverSort:        sortBy,
		StrategyID:          m.strategyID,
		BtSymbol:            m.btSymbol,
		BtRange:             m.btRange,
		QuoteSymbol:         m.quoteSymbol,
		QuoteRange:          m.quoteRange,
		IncludeQuantSession: m.activeTab == tabBacktest,
	}
}

func (m *AppModel) fetchWorkspaceCmd() tea.Cmd {
	if m.client == nil {
		return nil
	}
	cl := m.client
	q := m.buildQuery()
	seq := m.nextSeq()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		ws, err := cl.GetWorkspace(ctx, q)
		return workspaceLoadedMsg{seq: seq, ws: ws, err: err}
	}
}

func (m *AppModel) fetchNewsCmd(force bool) tea.Cmd {
	if m.client == nil || (m.newsLoading && !force) {
		return nil
	}
	m.newsLoading = true
	cl := m.client
	var syms []string
	for _, h := range m.ws.GlobalSummary.Holdings {
		syms = append(syms, h.Symbol)
		if len(syms) >= 5 {
			break
		}
	}
	for sym := range m.ws.Watchlist {
		if len(syms) >= 8 {
			break
		}
		syms = append(syms, sym)
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		resp, err := cl.GetNews(ctx, "", syms, 50)
		return newsLoadedMsg{resp: resp, err: err}
	}
}

func (m *AppModel) fetchBlotterCmd() tea.Cmd {
	if m.client == nil {
		return nil
	}
	cl := m.client
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		orders, err1 := cl.ListOrders(ctx, "", 80)
		ledger, err2 := cl.ListPaperLedger(ctx, 50)
		if err1 != nil {
			return blotterLoadedMsg{err: err1}
		}
		return blotterLoadedMsg{orders: orders, ledger: ledger, err: err2}
	}
}

func (m *AppModel) mutateAndReloadCmd(successMsg string, fn func(ctx context.Context) error) tea.Cmd {
	if m.client == nil {
		return nil
	}
	cl := m.client
	q := m.buildQuery()
	seq := m.nextSeq()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := fn(ctx); err != nil {
			return workspaceLoadedMsg{seq: seq, isMutation: true, err: err}
		}
		ws, err := cl.GetWorkspace(ctx, q)
		return workspaceLoadedMsg{seq: seq, isMutation: true, ws: ws, err: err, statusNote: successMsg}
	}
}

func (m *AppModel) submitPaperOrderCmd(req api.CreatePaperOrderRequest) tea.Cmd {
	return tea.Batch(
		m.mutateAndReloadCmd(
			fmt.Sprintf("Routed %s %s %s %s paper ticket", req.OrderType, req.Side, req.Quantity.String(), req.Symbol),
			func(ctx context.Context) error {
				_, err := m.client.CreateOrder(ctx, req)
				return err
			},
		),
		m.fetchBlotterCmd(),
	)
}

func (m *AppModel) postDividendCmd(req api.PostPaperDividendRequest) tea.Cmd {
	return tea.Batch(
		m.mutateAndReloadCmd(
			fmt.Sprintf("Credited $%s/sh cash dividend on %s", req.PerShare.String(), req.Symbol),
			func(ctx context.Context) error {
				return m.client.PostPaperDividend(ctx, req)
			},
		),
		m.fetchBlotterCmd(),
	)
}

func (m *AppModel) markOnboardedCmd() tea.Cmd {
	t := true
	return m.mutateAndReloadCmd("", func(ctx context.Context) error {
		return m.client.UpdateSettings(ctx, api.UpdateSettingsRequest{Onboarded: &t})
	})
}

func (m *AppModel) seedDemoCmd() tea.Cmd {
	return tea.Batch(
		m.mutateAndReloadCmd(
			"★ Loaded Sample Quant Portfolio (4 accounts, 6 equities, 1Y OHLCV & risk desk)",
			func(ctx context.Context) error {
				return m.client.SeedDemoPortfolio(ctx)
			},
		),
		m.fetchBlotterCmd(),
	)
}

func (m *AppModel) saveStrategyCmd(st domain.QuantStrategy) tea.Cmd {
	cl := m.client
	q := m.buildQuery()
	q.IncludeQuantSession = true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		saved, err := cl.SaveStrategy(ctx, st)
		if err != nil {
			return strategySavedMsg{err: err}
		}
		q.StrategyID = saved.ID
		ws, err := cl.GetWorkspace(ctx, q)
		return strategySavedMsg{saved: saved, ws: ws, err: err}
	}
}

func (m *AppModel) exportWorkspaceCmd() tea.Cmd {
	cl := m.client
	req := api.ExportRequest{
		BtSymbol:   m.btSymbol,
		BtRange:    m.btRange,
		StrategyID: m.strategyID,
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		res, err := cl.ExportWorkspace(ctx, req)
		return exportDoneMsg{res: res, err: err}
	}
}

func (m *AppModel) toggleWatchlistCmd(symbol, name string) tea.Cmd {
	return m.mutateAndReloadCmd(
		fmt.Sprintf("Updated Watchlist ★ for %s", strings.ToUpper(symbol)),
		func(ctx context.Context) error {
			_, err := m.client.ToggleWatchlist(ctx, symbol, name)
			return err
		},
	)
}

func (m *AppModel) ensureTickerCmd(symbol, name string) tea.Cmd {
	cl := m.client
	tr := domain.Range1Y
	if m.activeTab == tabBacktest {
		tr = m.btRange
	} else if m.activeTab == tabQuote {
		tr = m.quoteRange
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		_ = cl.EnsureTicker(ctx, api.EnsureTickerRequest{
			Symbol:   symbol,
			Name:     name,
			Category: "Search",
			Range:    tr,
		})
		return nil
	}
}

func (m *AppModel) forceServerRefreshCmd() tea.Cmd {
	extra := []string{m.btSymbol, m.quoteSymbol}
	if m.activeTab == tabDiscover {
		for _, r := range m.ws.ScreenerRows {
			extra = append(extra, r.Symbol)
		}
	}
	tr := domain.Range1Y
	if m.activeTab == tabBacktest {
		tr = m.btRange
	} else if m.activeTab == tabQuote && (m.quoteRange == domain.Range2Y || m.quoteRange == domain.Range5Y) {
		tr = m.quoteRange
	}
	return tea.Batch(
		m.mutateAndReloadCmd(
			"Syncing live market quotes, RSS news wire, FX & OHLCV bars...",
			func(ctx context.Context) error {
				return m.client.Refresh(ctx, api.RefreshRequest{
					IncludeHistory: true,
					ExtraSymbols:   extra,
					HistoryRange:   tr,
				})
			},
		),
		m.fetchNewsCmd(true),
		m.fetchBlotterCmd(),
	)
}

func (m *AppModel) applyThemeCmd(themeID string) tea.Cmd {
	pal, _ := FindTheme(themeID)
	m.themeID = pal.ID
	m.styles = NewStyles(pal.ID)
	id := pal.ID
	return m.mutateAndReloadCmd(
		fmt.Sprintf("Theme → %s", pal.Name),
		func(ctx context.Context) error {
			return m.client.UpdateSettings(ctx, api.UpdateSettingsRequest{Theme: &id})
		},
	)
}

// activateTab switches workspace instantaneously (0ms local paint) and triggers lazy background data only if missing.
func (m *AppModel) activateTab(tab int) (tea.Model, tea.Cmd) {
	m.activeTab = (tab + totalTabs) % totalTabs
	switch m.activeTab {
	case tabBacktest:
		if m.ws.QuantSession == nil || m.ws.QuantSession.Symbol != m.btSymbol {
			return m, m.fetchWorkspaceCmd()
		}
	case tabNews:
		if !m.newsFetched {
			return m, m.fetchNewsCmd(false)
		}
	case tabBlotter:
		return m, m.fetchBlotterCmd()
	}
	return m, nil
}

func (m *AppModel) applyLiveSSESnapshot(snap api.LiveSnapshot) {
	m.sseConnected = true
	m.connErr = ""
	m.ws.Refreshing = snap.Refreshing
	if snap.LastSyncAt != nil {
		m.ws.LastSyncAt = snap.LastSyncAt
	}
	if len(snap.MarketTape) > 0 {
		m.ws.MarketTape = snap.MarketTape
	}
	if m.initialSynced && snap.BaseCurrency == m.ws.BaseCurrency && snap.NetWorth > 0 {
		m.ws.GlobalSummary.TotalNetWorth = decimal.NewFromFloat(snap.NetWorth)
		m.ws.GlobalSummary.DayChangeBase = decimal.NewFromFloat(snap.DayChangeBase)
		m.ws.GlobalSummary.DayChangePct = decimal.NewFromFloat(snap.DayChangePct)
	}
}

func (m *AppModel) applyWorkspaceResponse(ws api.WorkspaceResponse) {
	previousTriggered := make(map[int64]bool, len(m.ws.PriceAlerts))
	for _, alert := range m.ws.PriceAlerts {
		if alert.Status == domain.AlertTriggered {
			previousTriggered[alert.ID] = true
		}
	}
	m.connErr = ""
	// Preserve previously computed QuantSession if current tab didn't request a fresh one
	if ws.QuantSession == nil && m.ws.QuantSession != nil && m.ws.QuantSession.Symbol == m.btSymbol {
		ws.QuantSession = m.ws.QuantSession
	}
	m.ws = ws
	if ws.Watchlist == nil {
		m.ws.Watchlist = make(map[string]domain.WatchlistItem)
	}
	if ws.Theme != "" && ws.Theme != m.themeID {
		pal, _ := FindTheme(ws.Theme)
		m.themeID = pal.ID
		m.styles = NewStyles(pal.ID)
	}
	if ws.WeightMode == "invested" || ws.WeightMode == "net_worth" {
		m.weightMode = ws.WeightMode
	}
	if ws.ChartStyle == "arc" || ws.ChartStyle == "braille" {
		m.chartStyle = ws.ChartStyle
	}

	if m.initialSynced {
		for _, alert := range ws.PriceAlerts {
			if alert.Status != domain.AlertTriggered || previousTriggered[alert.ID] {
				continue
			}
			condition := "above"
			if alert.Condition == domain.AlertBelow {
				condition = "below"
			}
			fired := ""
			if alert.TriggeredPrice != nil {
				fired = " @ " + domain.FormatMoney(*alert.TriggeredPrice, ws.BaseCurrency, m.privacy)
			}
			m.setStatus(fmt.Sprintf("🔔 PRICE ALERT · %s crossed %s %s%s",
				alert.Symbol, condition, domain.FormatMoney(alert.Target, ws.BaseCurrency, m.privacy), fired))
			break
		}
	}

	if len(ws.Strategies) > 0 {
		foundIdx := -1
		for i, st := range ws.Strategies {
			if st.ID == m.strategyID || (m.strategyID == 0 && st.ID == ws.ActiveStrategyID) {
				foundIdx = i
				break
			}
		}
		if foundIdx >= 0 {
			m.strategyIdx = foundIdx
		} else {
			m.strategyIdx = clampInt(m.strategyIdx, 0, len(ws.Strategies)-1)
		}
		m.strategyID = ws.Strategies[m.strategyIdx].ID
	}

	items := []accountNavItem{{accountID: 0}}
	for i := range ws.GlobalSummary.Accounts {
		if ws.GlobalSummary.Accounts[i].Account.Type == domain.AccountBank {
			items = append(items, accountNavItem{
				accountID: ws.GlobalSummary.Accounts[i].Account.ID,
				val:       &m.ws.GlobalSummary.Accounts[i],
			})
		}
	}
	for i := range ws.GlobalSummary.Accounts {
		if ws.GlobalSummary.Accounts[i].Account.Type == domain.AccountBroker {
			items = append(items, accountNavItem{
				accountID: ws.GlobalSummary.Accounts[i].Account.ID,
				val:       &m.ws.GlobalSummary.Accounts[i],
			})
		}
	}
	m.accountItems = items
	m.filterAccountID = ws.ScopedSummary.FilterAccountID
	m.accountCursor = clampInt(m.accountCursor, 0, maxInt(0, len(m.accountItems)-1))
	for idx, it := range m.accountItems {
		if it.accountID == m.filterAccountID {
			m.accountCursor = idx
			break
		}
	}

	m.holdingCursor = clampInt(m.holdingCursor, 0, maxInt(0, len(ws.ScopedSummary.Holdings)-1))
	m.discoverCursor = clampInt(m.discoverCursor, 0, maxInt(0, len(ws.ScreenerRows)-1))

	if !m.initialSynced {
		m.initialSynced = true
		if len(ws.Accounts) == 0 {
			m.portfolioFocus = portFocusAccounts
			if !ws.Onboarded && !m.onboardingShown && m.modal.kind == modalNone {
				m.onboardingShown = true
				m.modal = newOnboardingModal()
			}
		}
	}
}

func (m *AppModel) activeStrategy() (domain.QuantStrategy, bool) {
	if len(m.ws.Strategies) == 0 {
		return domain.QuantStrategy{}, false
	}
	m.strategyIdx = clampInt(m.strategyIdx, 0, len(m.ws.Strategies)-1)
	return m.ws.Strategies[m.strategyIdx], true
}

func (m *AppModel) currentContextSymbol() string {
	switch m.activeTab {
	case tabPortfolio:
		if len(m.ws.ScopedSummary.Holdings) > 0 && m.holdingCursor < len(m.ws.ScopedSummary.Holdings) {
			return m.ws.ScopedSummary.Holdings[m.holdingCursor].Symbol
		}
	case tabDiscover:
		if len(m.ws.ScreenerRows) > 0 && m.discoverCursor < len(m.ws.ScreenerRows) {
			return m.ws.ScreenerRows[m.discoverCursor].Symbol
		}
	case tabBacktest:
		return m.btSymbol
	case tabQuote:
		return m.quoteSymbol
	case tabNews:
		items := m.filteredNewsItems()
		if len(items) > 0 && m.newsCursor < len(items) {
			return m.extractNewsPrimaryTicker(items[m.newsCursor])
		}
	case tabRisk:
		if len(m.ws.RiskAnalytics.Contributions) > 0 && m.riskCursor < len(m.ws.RiskAnalytics.Contributions) {
			return m.ws.RiskAnalytics.Contributions[m.riskCursor].Symbol
		}
	}
	return m.quoteSymbol
}

func (m *AppModel) findAccountByID(id int64) (domain.Account, bool) {
	for _, a := range m.ws.Accounts {
		if a.ID == id {
			return a, true
		}
	}
	return domain.Account{}, false
}

func (m *AppModel) findHoldingByID(id int64) (domain.Holding, bool) {
	for _, h := range m.ws.Holdings {
		if h.ID == id {
			return h, true
		}
	}
	return domain.Holding{}, false
}

func (m *AppModel) brokerAccounts() []domain.Account {
	var out []domain.Account
	for _, a := range m.ws.Accounts {
		if a.Type == domain.AccountBroker {
			out = append(out, a)
		}
	}
	return out
}

func (m *AppModel) openPaperOrderWithSymbol(prefill string) (tea.Model, tea.Cmd) {
	brokers := m.brokerAccounts()
	if len(brokers) == 0 {
		m.modal = newAddAccountModal(m.ws.BaseCurrency)
		m.modal.acctType = domain.AccountBroker
		m.modal.errMsg = "Create a BROKER account first to route paper orders"
		return m, nil
	}
	stratName := "Manual"
	if st, ok := m.activeStrategy(); ok {
		stratName = st.Name
	}
	m.modal = newPaperOrderModal(brokers, m.filterAccountID, prefill, stratName)
	return m, nil
}

func (m *AppModel) setStatus(msg string) {
	if msg == "" {
		return
	}
	m.statusMsg = msg
	m.statusAt = time.Now()
}

func (m *AppModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case sseLiveMsg:
		m.applyLiveSSESnapshot(api.LiveSnapshot(msg))
		return m, m.waitForSSECmd()

	case pollTickMsg:
		return m, tea.Batch(m.fetchWorkspaceCmd(), m.schedulePollCmd())

	case workspaceLoadedMsg:
		if msg.err != nil {
			if msg.isMutation {
				m.setStatus("⚠ " + msg.err.Error())
			} else {
				m.connErr = msg.err.Error()
			}
			return m, nil
		}
		if !msg.isMutation && msg.seq < m.appliedSeq {
			return m, nil // drop stale out-of-order HTTP response
		}
		m.appliedSeq = msg.seq
		m.applyWorkspaceResponse(msg.ws)
		if msg.statusNote != "" {
			m.setStatus(msg.statusNote)
		}
		return m, nil

	case newsLoadedMsg:
		m.newsLoading = false
		if msg.err == nil && len(msg.resp.Items) > 0 {
			m.newsItems = msg.resp.Items
			m.newsFetched = true
		}
		return m, nil

	case blotterLoadedMsg:
		if msg.err == nil {
			m.paperOrders = msg.orders
			m.paperLedger = msg.ledger
			m.blotterFetched = true
		}
		return m, nil

	case strategySavedMsg:
		if msg.err != nil {
			m.setStatus("⚠ Strategy error: " + msg.err.Error())
			return m, nil
		}
		m.strategyID = msg.saved.ID
		m.applyWorkspaceResponse(msg.ws)
		m.setStatus(fmt.Sprintf("Saved Quant Strategy %q and updated research session", msg.saved.Name))
		return m, nil

	case exportDoneMsg:
		if msg.err != nil {
			m.setStatus("⚠ Export failed: " + msg.err.Error())
			return m, nil
		}
		m.setStatus(fmt.Sprintf("Exported %s & %s",
			filepath.Base(msg.res.PortfolioCSVPath),
			filepath.Base(msg.res.TearsheetJSONPath),
		))
		return m, nil

	case tickerSearchResultMsg:
		if (m.modal.kind == modalTickerSearch || m.modal.kind == modalStock) &&
			strings.EqualFold(strings.TrimSpace(m.modal.inputs[0].Value()), msg.query) &&
			len(msg.results) > 0 {
			m.modal.searchResults = msg.results
			m.modal.searchIdx = clampInt(m.modal.searchIdx, 0, len(msg.results)-1)
		}
		return m, nil

	case tea.MouseMsg:
		return m.handleMouse(msg)

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if m.modal.kind != modalNone {
			return m.updateModal(msg)
		}
		return m.handleWorkspaceKey(msg)
	}
	return m, nil
}

func (m *AppModel) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if msg.Action == tea.MouseActionPress {
		switch msg.Button {
		case tea.MouseButtonWheelUp:
			m.scrollActiveList(-2)
			return m, nil
		case tea.MouseButtonWheelDown:
			m.scrollActiveList(2)
			return m, nil
		case tea.MouseButtonLeft:
			if m.modal.kind == modalNone && msg.Y == 0 {
				for _, reg := range m.tabRegions {
					if msg.X >= reg.startX && msg.X <= reg.endX {
						return m.activateTab(reg.tabIdx)
					}
				}
			}
		}
	}
	return m, nil
}

func (m *AppModel) scrollActiveList(delta int) {
	if m.modal.kind != modalNone {
		switch m.modal.kind {
		case modalCommandPalette:
			m.modal.paletteIdx = clampInt(m.modal.paletteIdx+delta, 0, maxInt(0, len(m.modal.paletteFiltered)-1))
		case modalTickerSearch:
			m.modal.searchIdx = clampInt(m.modal.searchIdx+delta, 0, maxInt(0, len(m.modal.searchResults)-1))
		case modalOnboarding:
			m.modal.onboardIdx = clampInt(m.modal.onboardIdx+delta, 0, 2)
		}
		return
	}

	switch m.activeTab {
	case tabPortfolio:
		if m.portfolioFocus == portFocusHoldings {
			m.holdingCursor = clampInt(m.holdingCursor+delta, 0, maxInt(0, len(m.ws.ScopedSummary.Holdings)-1))
		}
	case tabDiscover:
		m.discoverCursor = clampInt(m.discoverCursor+delta, 0, maxInt(0, len(m.ws.ScreenerRows)-1))
	case tabBacktest:
		if m.quantModeIdx == 3 && m.ws.QuantSession != nil {
			m.csCursor = clampInt(m.csCursor+delta, 0, maxInt(0, len(m.ws.QuantSession.CrossSection.Assets)-1))
		} else if m.ws.Backtest != nil {
			m.btTradeCursor = clampInt(m.btTradeCursor+delta, 0, maxInt(0, len(m.ws.Backtest.Trades)-1))
		}
	case tabNews:
		items := m.filteredNewsItems()
		m.newsCursor = clampInt(m.newsCursor+delta, 0, maxInt(0, len(items)-1))
	case tabInbox:
		items := m.buildDeskMailItems()
		m.mailCursor = clampInt(m.mailCursor+delta, 0, maxInt(0, len(items)-1))
	case tabRisk:
		m.riskCursor = clampInt(m.riskCursor+delta, 0, maxInt(0, len(m.ws.RiskAnalytics.Contributions)-1))
	case tabBlotter:
		m.orderCursor = clampInt(m.orderCursor+delta, 0, maxInt(0, len(m.paperOrders)-1))
	}
}

func (m *AppModel) jumpToBacktest(symbol string) (tea.Model, tea.Cmd) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	if sym == "" {
		return m, nil
	}
	m.btSymbol = sym
	m.quoteSymbol = sym
	m.btTradeCursor = 0
	m.btTradeScroll = 0
	m.activeTab = tabBacktest
	m.setStatus(fmt.Sprintf("Opened %s in Renaissance Quant Lab (%s)...", sym, m.btRange))
	return m, m.fetchWorkspaceCmd()
}

func (m *AppModel) jumpToQuote(symbol string) (tea.Model, tea.Cmd) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	if sym == "" {
		return m, nil
	}
	m.quoteSymbol = sym
	m.activeTab = tabQuote
	m.setStatus(fmt.Sprintf("Opened %s <DES> Security Terminal...", sym))
	return m, m.fetchWorkspaceCmd()
}

func (m *AppModel) openAddStockWithSymbol(prefill string) (tea.Model, tea.Cmd) {
	brokers := m.brokerAccounts()
	if len(brokers) == 0 {
		m.modal = newAddAccountModal(m.ws.BaseCurrency)
		m.modal.acctType = domain.AccountBroker
		m.modal.errMsg = "Create a BROKER account first (e.g. IBKR, Fidelity) to hold stocks"
		return m, nil
	}
	m.modal = newAddStockModal(brokers, m.filterAccountID, prefill)
	return m, nil
}

func (m *AppModel) handleWorkspaceKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	switch key {
	case "q":
		return m, tea.Quit
	case "?":
		m.modal = modalState{kind: modalHelp}
		return m, nil
	case "/", ":", "ctrl+k":
		m.modal = newCommandPaletteModal()
		return m, nil
	case "W":
		m.modal = newOnboardingModal()
		return m, nil
	case "D":
		return m, m.seedDemoCmd()
	case "E":
		return m, m.exportWorkspaceCmd()
	case "1", "f1":
		return m.activateTab(tabOverview)
	case "2", "f2":
		return m.activateTab(tabPortfolio)
	case "3", "f3":
		return m.activateTab(tabDiscover)
	case "4", "f4":
		return m.activateTab(tabBacktest)
	case "5", "f5":
		return m.activateTab(tabQuote)
	case "6", "f6":
		return m.activateTab(tabNews)
	case "7", "f7":
		return m.activateTab(tabInbox)
	case "8", "f8":
		return m.activateTab(tabRisk)
	case "9", "f9":
		return m.activateTab(tabBlotter)
	case "tab":
		return m.activateTab(m.activeTab + 1)
	case "shift+tab":
		return m.activateTab(m.activeTab - 1)
	case "t":
		_, idx := FindTheme(m.themeID)
		next := BuiltinThemes[(idx+1)%len(BuiltinThemes)]
		return m, m.applyThemeCmd(next.ID)
	case "p", "*":
		m.privacy = !m.privacy
		if m.privacy {
			m.setStatus("Stealth / Privacy Mode ON ($****)")
		} else {
			m.setStatus("Stealth / Privacy Mode OFF")
		}
		return m, nil
	case "v":
		return m.cycleVisualMode()
	case "home", "g":
		if m.activeTab == tabQuote {
			// Keep 'g' convenient in Quote <DES> while Home always jumps top
			return m.cycleVisualMode()
		}
		m.scrollActiveList(-9999)
		return m, nil
	case "end", "G":
		m.scrollActiveList(9999)
		return m, nil
	case "pgdown", "ctrl+d":
		m.scrollActiveList(8)
		return m, nil
	case "pgup", "ctrl+u":
		m.scrollActiveList(-8)
		return m, nil
	case "c":
		m.modal = newCurrencyModal(m.ws.BaseCurrency)
		return m, nil
	case "a":
		m.modal = newAddAccountModal(m.ws.BaseCurrency)
		return m, nil
	case "f":
		target := "quote"
		if m.activeTab == tabBacktest {
			target = "backtest"
		} else if m.activeTab == tabDiscover {
			target = "discover"
		}
		m.modal = newTickerSearchModal(target)
		return m, nil
	case "r":
		return m, m.forceServerRefreshCmd()
	}

	switch m.activeTab {
	case tabOverview:
		return m.handleOverviewKey(key)
	case tabPortfolio:
		return m.handlePortfolioKey(key)
	case tabDiscover:
		return m.handleDiscoverKey(key)
	case tabBacktest:
		return m.handleBacktestKey(key)
	case tabQuote:
		return m.handleQuoteKey(key)
	case tabNews:
		return m.handleNewsKey(key)
	case tabInbox:
		return m.handleInboxKey(key)
	case tabRisk:
		return m.handleRiskKey(key)
	case tabBlotter:
		return m.handleBlotterKey(key)
	}
	return m, nil
}

func (m *AppModel) cycleVisualMode() (tea.Model, tea.Cmd) {
	switch m.activeTab {
	case tabBacktest:
		m.quantModeIdx = (m.quantModeIdx + 1) % len(quantLabModes)
		m.setStatus("Quant Session Mode → " + quantLabModes[m.quantModeIdx])
		if m.ws.QuantSession == nil {
			return m, m.fetchWorkspaceCmd()
		}
		return m, nil
	case tabQuote:
		switch m.quoteChartMode {
		case "candle":
			m.quoteChartMode = "braille"
			m.setStatus("Quote Chart → Smooth Braille + SMA(20)")
		case "braille":
			m.quoteChartMode = "arc"
			m.setStatus("Quote Chart → Arc Line + SMA(20)")
		default:
			m.quoteChartMode = "candle"
			m.setStatus("Quote Chart → Bloomberg OHLC Candlesticks")
		}
		return m, nil
	default:
		next := "arc"
		if m.chartStyle == "arc" {
			next = "braille"
		}
		m.chartStyle = next
		return m, m.mutateAndReloadCmd("Chart style → "+next, func(ctx context.Context) error {
			return m.client.UpdateSettings(ctx, api.UpdateSettingsRequest{ChartStyle: &next})
		})
	}
}

func (m *AppModel) handleOverviewKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "[":
		return m.cycleTimeRange(-1)
	case "]":
		return m.cycleTimeRange(1)
	case "s":
		return m.openAddStockWithSymbol("")
	case "o":
		return m.openPaperOrderWithSymbol(m.currentContextSymbol())
	}
	return m, nil
}

func (m *AppModel) handlePortfolioKey(key string) (tea.Model, tea.Cmd) {
	holdings := m.ws.ScopedSummary.Holdings
	switch key {
	case "left", "h":
		m.portfolioFocus = portFocusAccounts
		return m, nil
	case "right", "l":
		m.portfolioFocus = portFocusHoldings
		return m, nil
	case "up", "k":
		return m.movePortfolioCursor(-1)
	case "down", "j":
		return m.movePortfolioCursor(1)
	case "%":
		next := "invested"
		if m.weightMode == "invested" {
			next = "net_worth"
		}
		m.weightMode = next
		return m, m.mutateAndReloadCmd("Updated PORT% column mode", func(ctx context.Context) error {
			return m.client.UpdateSettings(ctx, api.UpdateSettingsRequest{WeightMode: &next})
		})
	case "s":
		return m.openAddStockWithSymbol("")
	case "o":
		return m.openPaperOrderWithSymbol(m.currentContextSymbol())
	case "u", "$":
		if m.accountCursor > 0 && m.accountCursor < len(m.accountItems) {
			if acct, ok := m.findAccountByID(m.accountItems[m.accountCursor].accountID); ok {
				m.modal = newQuickCashModal(acct)
				return m, nil
			}
		}
		if len(m.ws.Accounts) == 1 {
			m.modal = newQuickCashModal(m.ws.Accounts[0])
			return m, nil
		}
		m.portfolioFocus = portFocusAccounts
		m.setStatus("Select an account on the left first to quick-update cash balance")
		return m, nil
	case "i":
		if len(holdings) > 0 && m.holdingCursor < len(holdings) {
			return m.jumpToQuote(holdings[m.holdingCursor].Symbol)
		}
	case "enter":
		if m.portfolioFocus == portFocusHoldings && len(holdings) > 0 && m.holdingCursor < len(holdings) {
			return m.jumpToQuote(holdings[m.holdingCursor].Symbol)
		}
		return m.openEditForPortfolioSelection(), nil
	case "b":
		if len(holdings) > 0 && m.holdingCursor < len(holdings) {
			return m.jumpToBacktest(holdings[m.holdingCursor].Symbol)
		}
	case "w":
		if len(holdings) > 0 && m.holdingCursor < len(holdings) {
			row := holdings[m.holdingCursor]
			return m, m.toggleWatchlistCmd(row.Symbol, row.Name)
		}
	case "e":
		return m.openEditForPortfolioSelection(), nil
	case "d", "backspace":
		return m.openDeleteForPortfolioSelection(), nil
	}
	return m, nil
}

func (m *AppModel) handleDiscoverKey(key string) (tea.Model, tea.Cmd) {
	rows := m.ws.ScreenerRows
	switch key {
	case "up", "k":
		m.scrollActiveList(-1)
	case "down", "j":
		m.scrollActiveList(1)
	case "left", "h":
		m.discoverCatIdx = (m.discoverCatIdx - 1 + len(domain.UniverseCategories)) % len(domain.UniverseCategories)
		m.discoverCursor = 0
		m.discoverScroll = 0
		return m, m.fetchWorkspaceCmd()
	case "right", "l":
		m.discoverCatIdx = (m.discoverCatIdx + 1) % len(domain.UniverseCategories)
		m.discoverCursor = 0
		m.discoverScroll = 0
		return m, m.fetchWorkspaceCmd()
	case ",", "<":
		return m, m.cycleActiveStrategy(-1)
	case ".", ">":
		return m, m.cycleActiveStrategy(1)
	case "o":
		m.discoverSortIdx = (m.discoverSortIdx + 1) % len(quant.AllSortFields)
		m.discoverCursor = 0
		m.discoverScroll = 0
		m.setStatus("Screener sorted by " + string(quant.AllSortFields[m.discoverSortIdx]))
		return m, m.fetchWorkspaceCmd()
	case "w":
		if len(rows) > 0 && m.discoverCursor < len(rows) {
			r := rows[m.discoverCursor]
			return m, m.toggleWatchlistCmd(r.Symbol, r.Name)
		}
	case "i", "enter":
		if len(rows) > 0 && m.discoverCursor < len(rows) {
			return m.jumpToQuote(rows[m.discoverCursor].Symbol)
		}
	case "b":
		if len(rows) > 0 && m.discoverCursor < len(rows) {
			return m.jumpToBacktest(rows[m.discoverCursor].Symbol)
		}
	case "s":
		return m.openAddStockWithSymbol(m.currentContextSymbol())
	case "n":
		m.modal = newStrategyEditorModal(domain.QuantStrategy{}, false)
	case "e":
		if st, ok := m.activeStrategy(); ok {
			m.modal = newStrategyEditorModal(st, true)
		}
	}
	return m, nil
}

func (m *AppModel) handleBacktestKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case ",", "<":
		return m, m.cycleActiveStrategy(-1)
	case ".", ">":
		return m, m.cycleActiveStrategy(1)
	case "left", "h":
		m.quantModeIdx = (m.quantModeIdx - 1 + len(quantLabModes)) % len(quantLabModes)
		return m, nil
	case "right", "l":
		m.quantModeIdx = (m.quantModeIdx + 1) % len(quantLabModes)
		return m, nil
	case "[":
		return m.cycleBacktestRange(-1)
	case "]":
		return m.cycleBacktestRange(1)
	case "up", "k":
		m.scrollActiveList(-1)
	case "down", "j":
		m.scrollActiveList(1)
	case "i":
		return m.jumpToQuote(m.btSymbol)
	case "n":
		m.modal = newStrategyEditorModal(domain.QuantStrategy{}, false)
	case "e":
		if st, ok := m.activeStrategy(); ok {
			m.modal = newStrategyEditorModal(st, true)
		}
	case "x", "d":
		if st, ok := m.activeStrategy(); ok {
			if st.IsBuiltin {
				m.setStatus("Built-in preset strategies cannot be deleted (press [e] to customize or [n] to write a new one)")
				return m, nil
			}
			m.modal = newDeleteModal(deleteStrategyTarget, st.ID, st.Name)
		}
	case "s":
		return m.openAddStockWithSymbol(m.btSymbol)
	case "o":
		return m.openPaperOrderWithSymbol(m.btSymbol)
	case "enter":
		if m.quantModeIdx == 3 && m.ws.QuantSession != nil {
			assets := m.ws.QuantSession.CrossSection.Assets
			if len(assets) > 0 && m.csCursor < len(assets) {
				m.quantModeIdx = 0
				return m.jumpToBacktest(assets[m.csCursor].Symbol)
			}
		}
		return m, m.forceServerRefreshCmd()
	}
	return m, nil
}

func (m *AppModel) handleQuoteKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "[":
		return m.cycleQuoteRange(-1)
	case "]":
		return m.cycleQuoteRange(1)
	case "b":
		return m.jumpToBacktest(m.quoteSymbol)
	case "s":
		return m.openAddStockWithSymbol(m.quoteSymbol)
	case "o":
		return m.openPaperOrderWithSymbol(m.quoteSymbol)
	case "!":
		lastPrice := 0.0
		if sec := m.ws.SecurityDetail; sec != nil && strings.EqualFold(sec.Symbol, m.quoteSymbol) {
			lastPrice = sec.Price
		}
		m.modal = newPriceAlertModal(m.quoteSymbol, lastPrice)
		return m, nil
	case "w":
		name := m.quoteSymbol
		if m.ws.SecurityDetail != nil && m.ws.SecurityDetail.Name != "" {
			name = m.ws.SecurityDetail.Name
		}
		return m, m.toggleWatchlistCmd(m.quoteSymbol, name)
	}
	return m, nil
}

func (m *AppModel) handleNewsKey(key string) (tea.Model, tea.Cmd) {
	items := m.filteredNewsItems()
	switch key {
	case "up", "k":
		m.scrollActiveList(-1)
	case "down", "j":
		m.scrollActiveList(1)
	case "left", "h":
		m.newsTabIdx = (m.newsTabIdx - 1 + len(newsFilterTabs)) % len(newsFilterTabs)
		m.newsCursor = 0
		m.newsScroll = 0
	case "right", "l":
		m.newsTabIdx = (m.newsTabIdx + 1) % len(newsFilterTabs)
		m.newsCursor = 0
		m.newsScroll = 0
	case "enter", "i":
		if len(items) > 0 && m.newsCursor < len(items) {
			return m.jumpToQuote(m.extractNewsPrimaryTicker(items[m.newsCursor]))
		}
	case "b":
		if len(items) > 0 && m.newsCursor < len(items) {
			return m.jumpToBacktest(m.extractNewsPrimaryTicker(items[m.newsCursor]))
		}
	case "s":
		if len(items) > 0 && m.newsCursor < len(items) {
			return m.openAddStockWithSymbol(m.extractNewsPrimaryTicker(items[m.newsCursor]))
		}
	case "w":
		if len(items) > 0 && m.newsCursor < len(items) {
			sym := m.extractNewsPrimaryTicker(items[m.newsCursor])
			return m, m.toggleWatchlistCmd(sym, sym)
		}
	}
	return m, nil
}

func (m *AppModel) handleInboxKey(key string) (tea.Model, tea.Cmd) {
	items := m.buildDeskMailItems()
	switch key {
	case "up", "k":
		m.scrollActiveList(-1)
		if items2 := m.buildDeskMailItems(); m.mailCursor < len(items2) {
			m.mailRead[items2[m.mailCursor].ID] = true
		}
	case "down", "j":
		m.scrollActiveList(1)
		if items2 := m.buildDeskMailItems(); m.mailCursor < len(items2) {
			m.mailRead[items2[m.mailCursor].ID] = true
		}
	case "left", "h":
		m.mailFolderIdx = (m.mailFolderIdx - 1 + len(mailFolders)) % len(mailFolders)
		m.mailCursor = 0
		m.mailScroll = 0
	case "right", "l":
		m.mailFolderIdx = (m.mailFolderIdx + 1) % len(mailFolders)
		m.mailCursor = 0
		m.mailScroll = 0
	case "n":
		m.modal = newComposeMailModal()
	case "enter":
		if len(items) > 0 && m.mailCursor < len(items) {
			it := items[m.mailCursor]
			m.mailRead[it.ID] = true
			if it.ActionSym != "" {
				return m.jumpToQuote(it.ActionSym)
			}
			return m.activateTab(it.ActionTab)
		}
	}
	return m, nil
}

func (m *AppModel) handleRiskKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up", "k":
		m.scrollActiveList(-1)
	case "down", "j":
		m.scrollActiveList(1)
	case "o":
		m.riskSortIdx = (m.riskSortIdx + 1) % len(riskSortModes)
		m.riskCursor = 0
		m.riskScroll = 0
	case "enter", "i":
		sym := m.currentContextSymbol()
		if sym != "" {
			return m.jumpToQuote(sym)
		}
	case "b":
		sym := m.currentContextSymbol()
		if sym != "" {
			return m.jumpToBacktest(sym)
		}
	}
	return m, nil
}

func (m *AppModel) handleBlotterKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up", "k":
		m.scrollActiveList(-1)
	case "down", "j":
		m.scrollActiveList(1)
	case "o", "n":
		return m.openPaperOrderWithSymbol(m.quoteSymbol)
	case "V":
		m.modal = newDividendModal(m.quoteSymbol)
	case "F":
		if len(m.paperOrders) > 0 && m.orderCursor < len(m.paperOrders) {
			ord := m.paperOrders[m.orderCursor]
			if ord.Status != domain.OrderOpen {
				m.setStatus(fmt.Sprintf("Order #%d is already %s", ord.ID, ord.Status))
				return m, nil
			}
			return m, tea.Batch(
				m.mutateAndReloadCmd(fmt.Sprintf("Filled paper order #%d (%s %s)", ord.ID, ord.Side, ord.Symbol), func(ctx context.Context) error {
					_, err := m.client.FillOrder(ctx, ord.ID)
					return err
				}),
				m.fetchBlotterCmd(),
			)
		}
	case "x", "d":
		if len(m.paperOrders) > 0 && m.orderCursor < len(m.paperOrders) {
			ord := m.paperOrders[m.orderCursor]
			if ord.Status != domain.OrderOpen {
				m.setStatus(fmt.Sprintf("Only OPEN orders can be cancelled (order #%d is %s)", ord.ID, ord.Status))
				return m, nil
			}
			return m, tea.Batch(
				m.mutateAndReloadCmd(fmt.Sprintf("Cancelled open order #%d", ord.ID), func(ctx context.Context) error {
					_, err := m.client.CancelOrder(ctx, ord.ID)
					return err
				}),
				m.fetchBlotterCmd(),
			)
		}
	case "enter", "i":
		if len(m.paperOrders) > 0 && m.orderCursor < len(m.paperOrders) {
			return m.jumpToQuote(m.paperOrders[m.orderCursor].Symbol)
		}
	}
	return m, nil
}

func (m *AppModel) cycleActiveStrategy(delta int) tea.Cmd {
	if len(m.ws.Strategies) == 0 {
		return nil
	}
	m.strategyIdx = (m.strategyIdx + delta + len(m.ws.Strategies)) % len(m.ws.Strategies)
	m.strategyID = m.ws.Strategies[m.strategyIdx].ID
	m.btTradeCursor = 0
	m.btTradeScroll = 0
	m.setStatus("Active Quant Strategy → " + m.ws.Strategies[m.strategyIdx].Name)
	return m.fetchWorkspaceCmd()
}

func (m *AppModel) cycleBacktestRange(delta int) (tea.Model, tea.Cmd) {
	idx := 0
	for i, r := range domain.BacktestRanges {
		if r == m.btRange {
			idx = i
			break
		}
	}
	next := (idx + delta + len(domain.BacktestRanges)) % len(domain.BacktestRanges)
	m.btRange = domain.BacktestRanges[next]
	m.btTradeCursor = 0
	m.btTradeScroll = 0
	return m, m.fetchWorkspaceCmd()
}

func (m *AppModel) cycleQuoteRange(delta int) (tea.Model, tea.Cmd) {
	idx := 0
	for i, r := range quoteTimeRanges {
		if r == m.quoteRange {
			idx = i
			break
		}
	}
	next := (idx + delta + len(quoteTimeRanges)) % len(quoteTimeRanges)
	m.quoteRange = quoteTimeRanges[next]
	return m, m.fetchWorkspaceCmd()
}

func (m *AppModel) cycleTimeRange(delta int) (tea.Model, tea.Cmd) {
	idx := 0
	for i, r := range domain.AllTimeRanges {
		if r == m.timeRange {
			idx = i
			break
		}
	}
	next := (idx + delta + len(domain.AllTimeRanges)) % len(domain.AllTimeRanges)
	m.timeRange = domain.AllTimeRanges[next]
	return m, m.fetchWorkspaceCmd()
}

func (m *AppModel) movePortfolioCursor(delta int) (tea.Model, tea.Cmd) {
	if m.portfolioFocus == portFocusAccounts {
		if len(m.accountItems) == 0 {
			return m, nil
		}
		next := clampInt(m.accountCursor+delta, 0, len(m.accountItems)-1)
		if next != m.accountCursor {
			m.accountCursor = next
			m.filterAccountID = m.accountItems[next].accountID
			m.holdingCursor = 0
			m.holdingScroll = 0
			return m, m.fetchWorkspaceCmd()
		}
	} else {
		holdings := m.ws.ScopedSummary.Holdings
		if len(holdings) > 0 {
			m.holdingCursor = clampInt(m.holdingCursor+delta, 0, len(holdings)-1)
		}
	}
	return m, nil
}

func (m *AppModel) openEditForPortfolioSelection() tea.Model {
	if m.portfolioFocus == portFocusAccounts {
		if m.accountCursor <= 0 || m.accountCursor >= len(m.accountItems) {
			m.setStatus("Select a specific Bank or Broker account to edit (or press [a] to add one)")
			return m
		}
		if acct, ok := m.findAccountByID(m.accountItems[m.accountCursor].accountID); ok {
			m.modal = newEditAccountModal(acct)
		}
		return m
	}

	holdings := m.ws.ScopedSummary.Holdings
	if len(holdings) == 0 || m.holdingCursor >= len(holdings) {
		m.setStatus("No holding selected — press [s] to add a stock position")
		return m
	}
	row := holdings[m.holdingCursor]
	if row.HoldingID > 0 {
		h, ok1 := m.findHoldingByID(row.HoldingID)
		acct, ok2 := m.findAccountByID(row.AccountID)
		if ok1 && ok2 {
			m.modal = newEditStockModal(h, acct)
		}
		return m
	}
	lots := m.lotsForSymbol(row.Symbol)
	if len(lots) > 0 {
		m.modal = newLotPickerModal(row.Symbol, "edit", lots)
	}
	return m
}

func (m *AppModel) openDeleteForPortfolioSelection() tea.Model {
	if m.portfolioFocus == portFocusAccounts {
		if m.accountCursor <= 0 || m.accountCursor >= len(m.accountItems) {
			m.setStatus("Select a specific Bank or Broker account to delete")
			return m
		}
		item := m.accountItems[m.accountCursor]
		if item.val != nil {
			label := fmt.Sprintf("%s (%s)", item.val.Account.Name, item.val.Account.Type)
			m.modal = newDeleteModal(deleteAccountTarget, item.accountID, label)
		}
		return m
	}

	holdings := m.ws.ScopedSummary.Holdings
	if len(holdings) == 0 || m.holdingCursor >= len(holdings) {
		return m
	}
	row := holdings[m.holdingCursor]
	if row.HoldingID > 0 {
		label := fmt.Sprintf("%s (%s shares in %s)", row.Symbol, domain.FormatShares(row.Shares, m.privacy), row.AccountName)
		m.modal = newDeleteModal(deleteHoldingTarget, row.HoldingID, label)
		return m
	}
	lots := m.lotsForSymbol(row.Symbol)
	if len(lots) > 0 {
		m.modal = newLotPickerModal(row.Symbol, "delete", lots)
	}
	return m
}

func (m *AppModel) lotsForSymbol(symbol string) []lotChoice {
	acctNames := make(map[int64]string, len(m.ws.Accounts))
	for _, a := range m.ws.Accounts {
		acctNames[a.ID] = a.Name
	}
	var out []lotChoice
	for _, h := range m.ws.Holdings {
		if strings.EqualFold(h.Symbol, symbol) {
			out = append(out, lotChoice{
				holding:     h,
				accountName: acctNames[h.AccountID],
			})
		}
	}
	return out
}

func (m *AppModel) View() string {
	if m.width < 58 || m.height < 16 {
		return "Terminal window too small — please resize to at least 68x18."
	}

	header := m.renderTopHeader()
	tape := m.renderMarketTape()
	footer := m.renderFooter()
	// Exact 3-row chrome (header=1, tape=1, footer=1) guaranteed by renderFixedBar!
	bodyH := maxInt(10, m.height-3)

	if m.modal.kind != modalNone {
		placed := lipgloss.Place(m.width, bodyH, lipgloss.Center, lipgloss.Center, m.renderModal())
		return lipgloss.JoinVertical(lipgloss.Left, header, tape, placed, footer)
	}

	var body string
	switch m.activeTab {
	case tabPortfolio:
		body = m.renderPortfolioTab(m.width, bodyH)
	case tabDiscover:
		body = m.renderDiscoverTab(m.width, bodyH)
	case tabBacktest:
		body = m.renderBacktestTab(m.width, bodyH)
	case tabQuote:
		body = m.renderQuoteTab(m.width, bodyH)
	case tabNews:
		body = m.renderNewsTab(m.width, bodyH)
	case tabInbox:
		body = m.renderInboxTab(m.width, bodyH)
	case tabRisk:
		body = m.renderRiskTab(m.width, bodyH)
	case tabBlotter:
		body = m.renderBlotterTab(m.width, bodyH)
	default:
		body = m.renderOverviewTab(m.width, bodyH)
	}

	return lipgloss.JoinVertical(lipgloss.Left, header, tape, body, footer)
}

func (m *AppModel) renderTopHeader() string {
	s := m.styles
	brand := s.Brand.Render("MYRIDA")

	// Compact labels when width < 134 so all 9 Bloomberg workspaces fit on 1 line with zero wrapping!
	compact := m.width < 134
	type tabDef struct {
		idx   int
		full  string
		short string
	}
	tabs := []tabDef{
		{tabOverview, "1 OVW", "1 OVW"},
		{tabPortfolio, "2 PORT", "2 PORT"},
		{tabDiscover, "3 SCR", "3 SCR"},
		{tabBacktest, "4 LAB", "4 LAB"},
		{tabQuote, "5 DES", "5 DES"},
		{tabNews, "6 TOP", "6 TOP"},
		{tabInbox, "7 MSG", "7 MSG"},
		{tabRisk, "8 RSK", "8 RSK"},
		{tabBlotter, "9 OMS", "9 OMS"},
	}

	activeStyle := s.TabActive
	inactiveStyle := s.TabInactive
	if compact {
		activeStyle = activeStyle.Padding(0, 1)
		inactiveStyle = inactiveStyle.Padding(0, 1)
	} else {
		activeStyle = activeStyle.Padding(0, 1)
		inactiveStyle = inactiveStyle.Padding(0, 1)
	}

	curX := 1 + lipgloss.Width(brand) + 1
	regions := make([]tabHitRegion, 0, len(tabs))
	var tabViews []string
	for _, tb := range tabs {
		lbl := tb.full
		if compact {
			lbl = tb.short
		}
		var rendered string
		if tb.idx == m.activeTab {
			rendered = activeStyle.Render(lbl)
		} else {
			rendered = inactiveStyle.Render(lbl)
		}
		w := lipgloss.Width(rendered)
		regions = append(regions, tabHitRegion{tabIdx: tb.idx, startX: curX, endX: curX + w - 1})
		curX += w
		tabViews = append(tabViews, rendered)
	}
	m.tabRegions = regions
	navBar := lipgloss.JoinHorizontal(lipgloss.Center, tabViews...)

	var syncBadge string
	switch {
	case m.connErr != "":
		syncBadge = s.ErrorText.Render("⚠ OFFLINE")
	case m.ws.Refreshing:
		syncBadge = s.BadgeWarn.Render("↻ SYNC")
	case m.sseConnected:
		syncBadge = s.BadgeLive.Render("● STREAM LIVE")
	default:
		syncBadge = s.BadgeLive.Render("● LINK OK")
	}

	themeBadge := s.BadgeAccent.Render(s.Palette.Name + " [t]")
	baseBadge := s.Badge.Render(m.ws.BaseCurrency + " [c]")
	var privBadge string
	if m.privacy {
		privBadge = s.BadgePrivacy.Render("STEALTH")
	}

	left := lipgloss.JoinHorizontal(lipgloss.Center, brand, " ", navBar)
	right := lipgloss.JoinHorizontal(lipgloss.Center, syncBadge, themeBadge, baseBadge, privBadge)
	innerW := maxInt(20, m.width-2)
	return renderFixedBar(s.AppHeader, m.width, joinLR(left, right, innerW))
}

func (m *AppModel) renderMarketTape() string {
	s := m.styles
	innerW := maxInt(20, m.width-2)
	if len(m.ws.MarketTape) == 0 {
		return renderFixedBar(s.StatusBar, m.width, s.Muted.Render("MARKET PULSE: Linking benchmark stream...   │   Press [/] or [:] for Bloomberg <GO> Omnibox"))
	}

	var items []string
	for _, it := range m.ws.MarketTape {
		if !it.HasQuote || it.Price <= 0 {
			items = append(items, s.Muted.Render(it.Symbol+" —"))
			continue
		}
		st := s.SignedStyle(it.DayChangePct > 0, it.DayChangePct < 0)
		arrow := "▲"
		if it.DayChangePct < 0 {
			arrow = "▼"
		}
		seg := fmt.Sprintf("%s %.2f %s",
			s.Bold.Render(it.Symbol),
			it.Price,
			st.Render(fmt.Sprintf("%s%+.2f%%", arrow, it.DayChangePct)),
		)
		items = append(items, seg)
	}

	tapeLeft := strings.Join(items, s.Muted.Render("  │  "))
	omniboxHint := s.KeyHint.Render("[/ or :]") + s.Muted.Render(" <GO>")
	return renderFixedBar(s.StatusBar, m.width, joinLR(tapeLeft, omniboxHint, innerW))
}

func (m *AppModel) formatAccountLine(idx int, name, ccyTag, amountStr string, width int, paneFocused bool) string {
	selected := idx == m.accountCursor
	prefix := "  "
	if selected {
		prefix = "▸ "
	}
	label := name
	if ccyTag != "" {
		label = fmt.Sprintf("%s (%s)", name, ccyTag)
	}
	amtW := runewidth.StringWidth(amountStr)
	maxLabelW := maxInt(4, width-2-amtW-1)
	label = truncateWidth(label, maxLabelW)
	gap := maxInt(1, width-2-runewidth.StringWidth(label)-amtW)
	raw := prefix + label + strings.Repeat(" ", gap) + amountStr

	if selected {
		if paneFocused {
			return m.styles.RowCursor.Width(width).Render(raw)
		}
		return m.styles.RowSelected.Width(width).Render(raw)
	}
	return m.styles.RowNormal.Render(raw)
}

func (m *AppModel) renderFooter() string {
	s := m.styles
	innerW := maxInt(20, m.width-2)

	if m.statusMsg != "" && time.Since(m.statusAt) < 6*time.Second {
		left := s.Accent.Render("» " + m.statusMsg)
		right := s.Muted.Render("[/] <GO>  [?] Help  [q] Quit")
		return renderFixedBar(s.StatusBar, m.width, joinLR(left, right, innerW))
	}

	items := []string{
		s.KeyHint.Render("1-9") + " Desk",
		s.KeyHint.Render("/ or :") + " <GO>",
	}

	switch m.activeTab {
	case tabOverview:
		items = append(items,
			s.KeyHint.Render("D")+" Demo",
			s.KeyHint.Render("a/s")+" +Acct/Stock",
			s.KeyHint.Render("o")+" Order",
			s.KeyHint.Render("[/]")+" Range",
			s.KeyHint.Render("6")+" News",
			s.KeyHint.Render("7")+" Mail",
		)
	case tabPortfolio:
		items = append(items,
			s.KeyHint.Render("h/l")+" Pane",
			s.KeyHint.Render("a/u")+" +Acct/Cash$",
			s.KeyHint.Render("s")+" +Stock",
			s.KeyHint.Render("o")+" Order",
			s.KeyHint.Render("i")+" <DES>",
			s.KeyHint.Render("b")+" Lab",
		)
	case tabDiscover:
		items = append(items,
			s.KeyHint.Render("h/l")+" Sector",
			s.KeyHint.Render(",/.")+" Alpha",
			s.KeyHint.Render("o")+" Sort",
			s.KeyHint.Render("Enter")+" <DES>",
			s.KeyHint.Render("b")+" Lab",
			s.KeyHint.Render("s")+" Buy",
		)
	case tabBacktest:
		items = append(items,
			s.KeyHint.Render("v/h/l")+" Session Mode",
			s.KeyHint.Render(",/.")+" Alpha",
			s.KeyHint.Render("[/]")+" 1Y..5Y",
			s.KeyHint.Render("n/e")+" +Write/Edit DSL",
			s.KeyHint.Render("o")+" Order",
			s.KeyHint.Render("E")+" Export",
		)
	case tabQuote:
		items = append(items,
			s.KeyHint.Render("f")+" Ticker",
			s.KeyHint.Render("v/g")+" Candle/Line",
			s.KeyHint.Render("[/]")+" 1M..5Y",
			s.KeyHint.Render("o")+" Order",
			s.KeyHint.Render("b")+" Lab",
			s.KeyHint.Render("w")+" ★",
		)
	case tabNews:
		items = append(items,
			s.KeyHint.Render("h/l")+" Wire Desk",
			s.KeyHint.Render("j/k")+" Story",
			s.KeyHint.Render("Enter/i")+" <DES>",
			s.KeyHint.Render("b")+" Lab",
			s.KeyHint.Render("r")+" Pull RSS",
		)
	case tabInbox:
		items = append(items,
			s.KeyHint.Render("h/l")+" Folder",
			s.KeyHint.Render("j/k")+" Message",
			s.KeyHint.Render("Enter")+" Action",
			s.KeyHint.Render("n")+" Compose Memo",
		)
	case tabRisk:
		items = append(items,
			s.KeyHint.Render("o")+" Sort Risk/Vol/Beta/ADV",
			s.KeyHint.Render("j/k")+" Asset",
			s.KeyHint.Render("Enter")+" <DES>",
			s.KeyHint.Render("b")+" Lab",
		)
	case tabBlotter:
		items = append(items,
			s.KeyHint.Render("o")+" +Order Ticket",
			s.KeyHint.Render("F")+" Fill Open",
			s.KeyHint.Render("x")+" Cancel",
			s.KeyHint.Render("V")+" Post Dividend",
			s.KeyHint.Render("Enter")+" <DES>",
		)
	}
	items = append(items, s.KeyHint.Render("?")+" Help", s.KeyHint.Render("q")+" Quit")
	return renderFixedBar(s.StatusBar, m.width, strings.Join(items, " │ "))
}

func padRight(s string, w int) string {
	sw := runewidth.StringWidth(s)
	if sw >= w {
		return s
	}
	return s + strings.Repeat(" ", w-sw)
}

func padLeft(s string, w int) string {
	sw := runewidth.StringWidth(s)
	if sw >= w {
		return s
	}
	return strings.Repeat(" ", w-sw) + s
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
