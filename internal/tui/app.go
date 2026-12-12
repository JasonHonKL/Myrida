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
)

const (
	tabOverview  = 0
	tabPortfolio = 1
	tabDiscover  = 2
	tabBacktest  = 3
	tabQuote     = 4
)

type pollTickMsg time.Time

type workspaceLoadedMsg struct {
	ws        api.WorkspaceResponse
	err       error
	statusNote string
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

	themeID string
	styles  Styles

	width  int
	height int

	activeTab        int
	portfolioFocus   int
	weightMode       string
	chartStyle       string
	quoteChartMode   string // "candle" | "braille" | "arc"
	privacy          bool
	timeRange        domain.TimeRange
	filterAccountID  int64
	initialSynced    bool
	onboardingShown  bool
	tabRegions       []tabHitRegion

	accountItems  []accountNavItem
	accountCursor int
	accountScroll int

	holdingCursor int
	holdingScroll int

	discoverCatIdx  int
	discoverSortIdx int
	discoverCursor  int
	discoverScroll  int

	strategyIdx   int
	strategyID    int64
	btSymbol      string
	btRange       domain.TimeRange
	btTradeCursor int
	btTradeScroll int

	quoteSymbol string
	quoteRange  domain.TimeRange

	connErr   string
	statusMsg string
	statusAt  time.Time

	modal modalState
}

func NewAppModel(cl *client.Client) *AppModel {
	m := &AppModel{
		client:         cl,
		themeID:        "tokyo_night",
		styles:         NewStyles("tokyo_night"),
		width:          128,
		height:         38,
		activeTab:      tabOverview,
		portfolioFocus: portFocusHoldings,
		weightMode:     "net_worth",
		chartStyle:     "braille",
		quoteChartMode: "candle", // Default Tab 5 Quote <DES> to Bloomberg OHLC Candlesticks!
		timeRange:      domain.Range1M,
		btSymbol:       "NVDA",
		btRange:        domain.Range1Y,
		quoteSymbol:    "NVDA",
		quoteRange:     domain.Range1Y,
		ws: api.WorkspaceResponse{
			BaseCurrency: "USD",
			Watchlist:    make(map[string]domain.WatchlistItem),
		},
	}

	// Fast initial synchronous fetch (< 5ms on local server) so frame 0 renders complete state immediately.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if ws, err := cl.GetWorkspace(ctx, m.buildQuery()); err == nil {
		m.applyWorkspaceResponse(ws)
	}
	return m
}

func (m *AppModel) Init() tea.Cmd {
	return tea.Batch(m.fetchWorkspaceCmd(), m.schedulePollCmd())
}

func (m *AppModel) schedulePollCmd() tea.Cmd {
	interval := 6 * time.Second
	if m.ws.Refreshing {
		interval = 900 * time.Millisecond
	}
	return tea.Tick(interval, func(t time.Time) tea.Msg {
		return pollTickMsg(t)
	})
}

func (m *AppModel) buildQuery() api.WorkspaceQuery {
	cat := domain.UniverseCategories[clampInt(m.discoverCatIdx, 0, len(domain.UniverseCategories)-1)]
	sortBy := quant.AllSortFields[clampInt(m.discoverSortIdx, 0, len(quant.AllSortFields)-1)]
	return api.WorkspaceQuery{
		FilterAccountID: m.filterAccountID,
		TimeRange:       m.timeRange,
		DiscoverCat:     cat,
		DiscoverSort:    sortBy,
		StrategyID:      m.strategyID,
		BtSymbol:        m.btSymbol,
		BtRange:         m.btRange,
		QuoteSymbol:     m.quoteSymbol,
		QuoteRange:      m.quoteRange,
	}
}

func (m *AppModel) fetchWorkspaceCmd() tea.Cmd {
	if m.client == nil {
		return nil
	}
	cl := m.client
	q := m.buildQuery()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		ws, err := cl.GetWorkspace(ctx, q)
		return workspaceLoadedMsg{ws: ws, err: err}
	}
}

func (m *AppModel) mutateAndReloadCmd(successMsg string, fn func(ctx context.Context) error) tea.Cmd {
	if m.client == nil {
		return nil
	}
	cl := m.client
	q := m.buildQuery()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := fn(ctx); err != nil {
			return workspaceLoadedMsg{err: err}
		}
		ws, err := cl.GetWorkspace(ctx, q)
		return workspaceLoadedMsg{ws: ws, err: err, statusNote: successMsg}
	}
}

func (m *AppModel) markOnboardedCmd() tea.Cmd {
	t := true
	return m.mutateAndReloadCmd("", func(ctx context.Context) error {
		return m.client.UpdateSettings(ctx, api.UpdateSettingsRequest{Onboarded: &t})
	})
}

func (m *AppModel) seedDemoCmd() tea.Cmd {
	return m.mutateAndReloadCmd(
		"★ Loaded Sample Quant Portfolio (4 accounts, 6 equities, 1Y OHLCV & risk metrics)",
		func(ctx context.Context) error {
			return m.client.SeedDemoPortfolio(ctx)
		},
	)
}

func (m *AppModel) saveStrategyCmd(st domain.QuantStrategy) tea.Cmd {
	cl := m.client
	q := m.buildQuery()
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
	var extra []string
	extra = append(extra, m.btSymbol, m.quoteSymbol)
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
	return m.mutateAndReloadCmd(
		"Queued background market quote, FX, and OHLCV sync on server...",
		func(ctx context.Context) error {
			return m.client.Refresh(ctx, api.RefreshRequest{
				IncludeHistory: true,
				ExtraSymbols:   extra,
				HistoryRange:   tr,
			})
		},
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

func (m *AppModel) applyWorkspaceResponse(ws api.WorkspaceResponse) {
	m.connErr = ""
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

	// Sync strategies selection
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

	// Build account sidebar items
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

	// Show welcoming First-Run Launchpad once if brand-new empty DB!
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

	case pollTickMsg:
		return m, tea.Batch(m.fetchWorkspaceCmd(), m.schedulePollCmd())

	case workspaceLoadedMsg:
		if msg.err != nil {
			m.connErr = msg.err.Error()
			m.setStatus("⚠ " + msg.err.Error())
			return m, nil
		}
		m.applyWorkspaceResponse(msg.ws)
		if msg.statusNote != "" {
			m.setStatus(msg.statusNote)
		}
		return m, nil

	case strategySavedMsg:
		if msg.err != nil {
			m.setStatus("⚠ Strategy error: " + msg.err.Error())
			return m, nil
		}
		m.strategyID = msg.saved.ID
		m.applyWorkspaceResponse(msg.ws)
		m.setStatus(fmt.Sprintf("Saved Quant Strategy %q and updated tearsheet", msg.saved.Name))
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
			return m.scrollByWheel(-1), nil
		case tea.MouseButtonWheelDown:
			return m.scrollByWheel(1), nil
		case tea.MouseButtonLeft:
			if m.modal.kind == modalNone && msg.Y == 0 {
				for _, reg := range m.tabRegions {
					if msg.X >= reg.startX && msg.X <= reg.endX {
						m.activeTab = reg.tabIdx
						return m, m.fetchWorkspaceCmd()
					}
				}
			}
		}
	}
	return m, nil
}

func (m *AppModel) scrollByWheel(delta int) tea.Model {
	if m.modal.kind != modalNone {
		switch m.modal.kind {
		case modalCommandPalette:
			m.modal.paletteIdx = clampInt(m.modal.paletteIdx+delta, 0, maxInt(0, len(m.modal.paletteFiltered)-1))
		case modalTickerSearch:
			m.modal.searchIdx = clampInt(m.modal.searchIdx+delta, 0, maxInt(0, len(m.modal.searchResults)-1))
		case modalOnboarding:
			m.modal.onboardIdx = clampInt(m.modal.onboardIdx+delta, 0, 2)
		}
		return m
	}
	switch m.activeTab {
	case tabPortfolio:
		m.holdingCursor = clampInt(m.holdingCursor+delta, 0, maxInt(0, len(m.ws.ScopedSummary.Holdings)-1))
	case tabDiscover:
		m.discoverCursor = clampInt(m.discoverCursor+delta, 0, maxInt(0, len(m.ws.ScreenerRows)-1))
	case tabBacktest:
		if m.ws.Backtest != nil {
			m.btTradeCursor = clampInt(m.btTradeCursor+delta, 0, maxInt(0, len(m.ws.Backtest.Trades)-1))
		}
	}
	return m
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
	m.setStatus(fmt.Sprintf("Opened %s in Quant Lab (%s)...", sym, m.btRange))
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
	case "1":
		m.activeTab = tabOverview
		return m, m.fetchWorkspaceCmd()
	case "2":
		m.activeTab = tabPortfolio
		return m, m.fetchWorkspaceCmd()
	case "3":
		m.activeTab = tabDiscover
		return m, m.fetchWorkspaceCmd()
	case "4":
		m.activeTab = tabBacktest
		return m, m.fetchWorkspaceCmd()
	case "5":
		m.activeTab = tabQuote
		return m, m.fetchWorkspaceCmd()
	case "tab":
		m.activeTab = (m.activeTab + 1) % 5
		return m, m.fetchWorkspaceCmd()
	case "shift+tab":
		m.activeTab = (m.activeTab + 4) % 5
		return m, m.fetchWorkspaceCmd()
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
	case "g":
		if m.activeTab == tabQuote {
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
		}
		next := "arc"
		if m.chartStyle == "arc" {
			next = "braille"
		}
		m.chartStyle = next
		return m, m.mutateAndReloadCmd("Chart style → "+next, func(ctx context.Context) error {
			return m.client.UpdateSettings(ctx, api.UpdateSettingsRequest{ChartStyle: &next})
		})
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
	}
	return m, nil
}

func (m *AppModel) handleOverviewKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "[":
		return m.cycleTimeRange(-1)
	case "]":
		return m.cycleTimeRange(1)
	case "s":
		return m.openAddStockWithSymbol("")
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
		if len(rows) > 0 {
			m.discoverCursor = clampInt(m.discoverCursor-1, 0, len(rows)-1)
		}
	case "down", "j":
		if len(rows) > 0 {
			m.discoverCursor = clampInt(m.discoverCursor+1, 0, len(rows)-1)
		}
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
		sym := ""
		if len(rows) > 0 && m.discoverCursor < len(rows) {
			sym = rows[m.discoverCursor].Symbol
		}
		return m.openAddStockWithSymbol(sym)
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
	case ",", "<", "left", "h":
		return m, m.cycleActiveStrategy(-1)
	case ".", ">", "right", "l":
		return m, m.cycleActiveStrategy(1)
	case "[":
		return m.cycleBacktestRange(-1)
	case "]":
		return m.cycleBacktestRange(1)
	case "up", "k":
		if m.ws.Backtest != nil && len(m.ws.Backtest.Trades) > 0 {
			m.btTradeCursor = clampInt(m.btTradeCursor-1, 0, len(m.ws.Backtest.Trades)-1)
		}
	case "down", "j":
		if m.ws.Backtest != nil && len(m.ws.Backtest.Trades) > 0 {
			m.btTradeCursor = clampInt(m.btTradeCursor+1, 0, len(m.ws.Backtest.Trades)-1)
		}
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
	case "enter":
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
	case "w":
		name := m.quoteSymbol
		if m.ws.SecurityDetail != nil && m.ws.SecurityDetail.Name != "" {
			name = m.ws.SecurityDetail.Name
		}
		return m, m.toggleWatchlistCmd(m.quoteSymbol, name)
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
	if m.width < 56 || m.height < 16 {
		return "Terminal window too small — please resize to at least 68x18."
	}

	header := m.renderTopHeader()
	tape := m.renderMarketTape()
	footer := m.renderFooter()
	bodyH := maxInt(10, m.height-lipgloss.Height(header)-lipgloss.Height(tape)-lipgloss.Height(footer))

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
	default:
		body = m.renderOverviewTab(m.width, bodyH)
	}

	return lipgloss.JoinVertical(lipgloss.Left, header, tape, body, footer)
}

func (m *AppModel) renderTopHeader() string {
	s := m.styles
	brand := s.Brand.Render("MYRIDA")

	tabs := []struct {
		idx   int
		label string
	}{
		{tabOverview, "1 Overview"},
		{tabPortfolio, "2 Portfolio"},
		{tabDiscover, "3 Discover"},
		{tabBacktest, "4 Quant Lab"},
		{tabQuote, "5 Quote <DES>"},
	}

	curX := 1 + lipgloss.Width(brand) + 2 // AppHeader has 1 left padding + brand + 2 spaces
	regions := make([]tabHitRegion, 0, len(tabs))
	var tabViews []string
	for _, tb := range tabs {
		var rendered string
		if tb.idx == m.activeTab {
			rendered = s.TabActive.Render(tb.label)
		} else {
			rendered = s.TabInactive.Render(tb.label)
		}
		w := lipgloss.Width(rendered)
		regions = append(regions, tabHitRegion{tabIdx: tb.idx, startX: curX, endX: curX + w - 1})
		curX += w
		tabViews = append(tabViews, rendered)
	}
	m.tabRegions = regions
	navBar := lipgloss.JoinHorizontal(lipgloss.Center, tabViews...)

	srvMode := "local"
	if m.client != nil && m.client.ModeLabel() != "" {
		srvMode = m.client.ModeLabel()
	}

	var syncBadge string
	switch {
	case m.connErr != "":
		syncBadge = s.ErrorText.Render("⚠ Server Offline")
	case m.ws.Refreshing:
		syncBadge = s.BadgeWarn.Render("↻ Syncing · " + srvMode)
	case m.ws.OfflineErr != "":
		syncBadge = s.BadgeWarn.Render("⚠ Cached · " + srvMode)
	default:
		syncBadge = s.BadgeLive.Render("● " + srvMode)
	}

	themeBadge := s.BadgeAccent.Render(s.Palette.Name + " [t]")
	baseBadge := s.Badge.Render(m.ws.BaseCurrency + " [c]")
	var privBadge string
	if m.privacy {
		privBadge = s.BadgePrivacy.Render("STEALTH [p]")
	}

	left := lipgloss.JoinHorizontal(lipgloss.Center, brand, "  ", navBar)
	right := lipgloss.JoinHorizontal(lipgloss.Center, syncBadge, themeBadge, baseBadge, privBadge)
	gap := maxInt(1, m.width-lipgloss.Width(left)-lipgloss.Width(right)-2)
	row := left
	if lipgloss.Width(left)+lipgloss.Width(right)+1 <= m.width-2 {
		row = left + strings.Repeat(" ", gap) + right
	}
	return s.AppHeader.Width(m.width).Render(row)
}

func (m *AppModel) renderMarketTape() string {
	s := m.styles
	if len(m.ws.MarketTape) == 0 {
		return s.StatusBar.Width(m.width).Render(s.Muted.Render("MARKET PULSE: Syncing benchmark tape...   │   Press [/] or [:] for Bloomberg <GO> Omnibox"))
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
	omniboxHint := s.KeyHint.Render("[/ or :]") + s.Muted.Render(" <GO> Omnibox")
	gap := maxInt(1, m.width-lipgloss.Width(tapeLeft)-lipgloss.Width(omniboxHint)-2)
	line := tapeLeft
	if lipgloss.Width(tapeLeft)+lipgloss.Width(omniboxHint)+2 <= m.width-2 {
		line = tapeLeft + strings.Repeat(" ", gap) + omniboxHint
	}
	return s.StatusBar.Width(m.width).Render(line)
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

	if m.statusMsg != "" && time.Since(m.statusAt) < 7*time.Second {
		msg := s.Accent.Render("» "+m.statusMsg) + "   " + s.Muted.Render("[/] <GO> Omnibox  [?] Help  [q] Quit")
		return s.StatusBar.Width(m.width).Render(truncateANSIOrPlain(msg, maxInt(20, m.width-2)))
	}

	items := []string{
		s.KeyHint.Render("1-5/Click") + " Tab",
		s.KeyHint.Render("/ or :") + " <GO>",
	}

	switch m.activeTab {
	case tabOverview:
		items = append(items,
			s.KeyHint.Render("D")+" Demo Tour",
			s.KeyHint.Render("a")+" +Acct",
			s.KeyHint.Render("s")+" +Stock",
			s.KeyHint.Render("[/]")+" Horizon",
			s.KeyHint.Render("E")+" Export",
			s.KeyHint.Render("t")+" Theme",
		)
	case tabPortfolio:
		items = append(items,
			s.KeyHint.Render("h/l")+" Pane",
			s.KeyHint.Render("a/u")+" +Acct/Cash$",
			s.KeyHint.Render("s")+" +Stock",
			s.KeyHint.Render("Enter/i")+" <DES>",
			s.KeyHint.Render("b")+" Backtest",
			s.KeyHint.Render("e/d")+" Edit/Del",
		)
	case tabDiscover:
		items = append(items,
			s.KeyHint.Render("h/l")+" Sector",
			s.KeyHint.Render(",/.")+" Strategy",
			s.KeyHint.Render("o")+" Sort",
			s.KeyHint.Render("Enter/i")+" <DES>",
			s.KeyHint.Render("b")+" Backtest",
			s.KeyHint.Render("s")+" Buy",
		)
	case tabBacktest:
		items = append(items,
			s.KeyHint.Render("f")+" Ticker",
			s.KeyHint.Render(",/.")+" Strategy",
			s.KeyHint.Render("[/]")+" 1Y/2Y/5Y",
			s.KeyHint.Render("n/e")+" +Write/Edit DSL",
			s.KeyHint.Render("i")+" <DES>",
			s.KeyHint.Render("E")+" Export",
		)
	case tabQuote:
		items = append(items,
			s.KeyHint.Render("f")+" Ticker",
			s.KeyHint.Render("g")+" Candle/Line",
			s.KeyHint.Render("[/]")+" 1M..5Y",
			s.KeyHint.Render("s")+" Buy",
			s.KeyHint.Render("b")+" Backtest",
			s.KeyHint.Render("w")+" ★",
		)
	}
	items = append(items, s.KeyHint.Render("?")+" Help", s.KeyHint.Render("q")+" Quit")
	return s.StatusBar.Width(m.width).Render(strings.Join(items, " │ "))
}

func truncateWidth(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	if runewidth.StringWidth(s) <= maxW {
		return s
	}
	if maxW <= 1 {
		return "…"
	}
	return runewidth.Truncate(s, maxW, "…")
}

func truncateANSIOrPlain(s string, maxW int) string {
	if lipgloss.Width(s) <= maxW {
		return s
	}
	return s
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
