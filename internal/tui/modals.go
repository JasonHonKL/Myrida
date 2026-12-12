package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/JasonHonKL/Myrida/internal/api"
	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/JasonHonKL/Myrida/internal/quant"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/shopspring/decimal"
)

type modalKind int

const (
	modalNone modalKind = iota
	modalOnboarding
	modalAccount
	modalQuickCash
	modalStock
	modalTickerSearch
	modalStrategyEditor
	modalCommandPalette
	modalLotPicker
	modalConfirmDelete
	modalCurrency
	modalPaperOrder
	modalDividend
	modalComposeMail
	modalPriceAlert
	modalHelp
)

type deleteTargetKind int

const (
	deleteAccountTarget deleteTargetKind = iota
	deleteHoldingTarget
	deleteStrategyTarget
	resetPortfolioTarget
)

type lotChoice struct {
	holding     domain.Holding
	accountName string
}

type paletteCommand struct {
	id       string
	title    string
	category string
	shortcut string
}

type tickerSearchResultMsg struct {
	query   string
	results []domain.TickerMatch
}

type modalState struct {
	kind   modalKind
	errMsg string

	// Onboarding Launchpad
	onboardIdx int

	// Account & Quick Cash modal
	isEdit    bool
	editID    int64
	acctType  domain.AccountType
	presetIdx int
	fieldIdx  int
	inputs    []textinput.Model

	// Stock modal
	brokers   []domain.Account
	brokerIdx int

	// Live Ticker Autocomplete / Search
	searchResults []domain.TickerMatch
	searchIdx     int
	lastQuery     string
	searchTarget  string // "discover" | "backtest" | "quote"

	// Strategy Editor
	stratID      int64
	stratBuiltin bool

	// Command Palette / Bloomberg <GO> Omnibox
	paletteBase     []paletteCommand
	paletteFiltered []paletteCommand
	paletteIdx      int

	// Lot picker modal
	lotSymbol string
	lots      []lotChoice
	lotIdx    int
	lotAction string // "edit" | "delete"

	// Delete modal
	delKind  deleteTargetKind
	delID    int64
	delLabel string

	// Base currency modal
	ccyIdx int

	// Paper OMS Order Ticket
	orderSideIdx int
	orderTypeIdx int

	// Price alert ticket
	alertSymbol string
	alertAbove  bool
}

func newTextInput(placeholder string, charLimit, width int, value string) textinput.Model {
	ti := textinput.New()
	ti.Placeholder = placeholder
	ti.CharLimit = charLimit
	ti.Width = width
	ti.SetValue(value)
	return ti
}

func newOnboardingModal() modalState {
	return modalState{
		kind:       modalOnboarding,
		onboardIdx: 0,
	}
}

func newAddAccountModal(defaultCurrency string) modalState {
	p0 := domain.PopularAccountPresets[0]
	inName := newTextInput("e.g. IBKR or Chase Checking", 40, 38, p0.Name)
	inName.Focus()
	inName.CursorEnd()
	inCcy := newTextInput("e.g. USD, EUR, HKD", 3, 38, defaultCurrency)
	inCash := newTextInput("0.00", 20, 38, "0")

	return modalState{
		kind:      modalAccount,
		isEdit:    false,
		acctType:  p0.Type,
		presetIdx: 0,
		fieldIdx:  1, // 0=Preset chips, 1=Name, 2=Type, 3=Currency, 4=Cash
		inputs:    []textinput.Model{inName, inCcy, inCash},
	}
}

func newEditAccountModal(a domain.Account) modalState {
	inName := newTextInput("Account name", 40, 38, a.Name)
	inName.Focus()
	inCcy := newTextInput("USD", 3, 38, a.Currency)
	inCash := newTextInput("0.00", 20, 38, a.CashBalance.String())

	return modalState{
		kind:     modalAccount,
		isEdit:   true,
		editID:   a.ID,
		acctType: a.Type,
		fieldIdx: 0,
		inputs:   []textinput.Model{inName, inCcy, inCash},
	}
}

func newQuickCashModal(a domain.Account) modalState {
	inCash := newTextInput("New cash balance", 20, 34, a.CashBalance.String())
	inCash.Focus()
	inCash.CursorEnd()
	return modalState{
		kind:     modalQuickCash,
		editID:   a.ID,
		delLabel: fmt.Sprintf("%s (%s)", a.Name, a.Currency),
		inputs:   []textinput.Model{inCash},
	}
}

func newAddStockModal(brokers []domain.Account, preferredAccountID int64, prefillSymbol string) modalState {
	bIdx := 0
	for i, b := range brokers {
		if b.ID == preferredAccountID {
			bIdx = i
			break
		}
	}
	symClean := strings.ToUpper(strings.TrimSpace(prefillSymbol))
	inSym := newTextInput("Type ticker or company (e.g. NVDA, nvidia, s&p)", 24, 42, symClean)
	inShares := newTextInput("e.g. 10 or 1.254", 20, 42, "")
	inCost := newTextInput("Optional (leave blank for N/A)", 20, 42, "")

	startField := 1
	if symClean != "" {
		startField = 2
		inShares.Focus()
	} else {
		inSym.Focus()
	}

	return modalState{
		kind:          modalStock,
		isEdit:        false,
		brokers:       brokers,
		brokerIdx:     bIdx,
		fieldIdx:      startField,
		inputs:        []textinput.Model{inSym, inShares, inCost},
		searchResults: domain.SearchLocalCatalog(symClean, 6),
		searchIdx:     0,
		lastQuery:     symClean,
	}
}

func newEditStockModal(h domain.Holding, broker domain.Account) modalState {
	inSym := newTextInput("", 16, 38, h.Symbol)
	inShares := newTextInput("e.g. 10 or 1.254", 20, 38, h.Shares.String())
	inShares.Focus()
	costStr := ""
	if h.AvgCost != nil {
		costStr = h.AvgCost.String()
	}
	inCost := newTextInput("Optional (leave blank for N/A)", 20, 38, costStr)

	return modalState{
		kind:      modalStock,
		isEdit:    true,
		editID:    h.ID,
		brokers:   []domain.Account{broker},
		brokerIdx: 0,
		fieldIdx:  0,
		inputs:    []textinput.Model{inSym, inShares, inCost},
	}
}

func newTickerSearchModal(target string) modalState {
	ti := newTextInput("Search ticker or company (e.g. nvidia, vanguard, TLT, coin)...", 40, 52, "")
	ti.Focus()
	return modalState{
		kind:          modalTickerSearch,
		searchTarget:  target,
		inputs:        []textinput.Model{ti},
		searchResults: domain.SearchLocalCatalog("", 8),
		searchIdx:     0,
	}
}

func newStrategyEditorModal(st domain.QuantStrategy, isEdit bool) modalState {
	name := st.Name
	desc := st.Description
	entry := st.EntryRule
	exit := st.ExitRule
	sl := ""
	if st.StopLossPct > 0 {
		sl = strconv.FormatFloat(st.StopLossPct, 'f', -1, 64)
	}
	tp := ""
	if st.TakeProfitPct > 0 {
		tp = strconv.FormatFloat(st.TakeProfitPct, 'f', -1, 64)
	}
	fee := strconv.FormatFloat(st.FeeBps, 'f', -1, 64)
	if !isEdit && st.Name == "" {
		entry = "rsi(14) < 35 and close > sma(100)"
		exit = "rsi(14) > 68 or cross_down(close, sma(50))"
		sl = "6"
		fee = "5"
	}
	capVal := st.InitialCapital
	if capVal <= 0 {
		capVal = 10000
	}
	capStr := strconv.FormatFloat(capVal, 'f', 0, 64)

	inName := newTextInput("e.g. My Alpha Mean Reversion", 48, 56, name)
	inDesc := newTextInput("Short thesis / notes", 80, 56, desc)
	inEntry := newTextInput("e.g. cross_up(ema(12), ema(26)) and rsi(14) < 70", 160, 56, entry)
	inExit := newTextInput("e.g. cross_down(ema(12), ema(26)) or rsi(14) > 82", 160, 56, exit)
	inSL := newTextInput("0 = disabled (e.g. 6.0)", 10, 20, sl)
	inTP := newTextInput("0 = disabled (e.g. 18.0)", 10, 20, tp)
	inFee := newTextInput("5 = 0.05% per side", 10, 20, fee)
	inCap := newTextInput("10000", 14, 20, capStr)

	startIdx := 0
	if isEdit {
		startIdx = 2
		inEntry.Focus()
	} else {
		inName.Focus()
	}
	id := int64(0)
	if isEdit {
		id = st.ID
	}

	return modalState{
		kind:         modalStrategyEditor,
		isEdit:       isEdit,
		stratID:      id,
		stratBuiltin: st.IsBuiltin,
		fieldIdx:     startIdx,
		inputs:       []textinput.Model{inName, inDesc, inEntry, inExit, inSL, inTP, inFee, inCap},
	}
}

func newCommandPaletteModal() modalState {
	cmds := []paletteCommand{
		{id: "tab:1", title: "1 Overview <OVW> — Executive Net Worth & Portfolio Risk", category: "Workspace", shortcut: "OVW"},
		{id: "tab:2", title: "2 Portfolio <PORT> — Bank & Broker Accounts & Holdings", category: "Workspace", shortcut: "PORT"},
		{id: "tab:3", title: "3 Discover <SCR> — Multi-Factor Quant Stock Recommendations", category: "Workspace", shortcut: "SCR"},
		{id: "tab:4", title: "4 Quant Lab <LAB> — PSR, Monthly Grid, 5×5 Sweep & Cross-Section IC", category: "Workspace", shortcut: "LAB"},
		{id: "tab:5", title: "5 Quote <DES> — Bloomberg Security Deep-Dive & Candlesticks", category: "Workspace", shortcut: "DES"},
		{id: "tab:6", title: "6 News <TOP> — Live Bloomberg Ranked Market Wire & Reader", category: "Workspace", shortcut: "TOP"},
		{id: "tab:7", title: "7 Desk Mail <MSG> — Morning Briefs, Risk Alerts & Memos", category: "Workspace", shortcut: "MSG"},
		{id: "tab:8", title: "8 Risk Cockpit <RSK> — Covariance Attribution, Factors & Stress", category: "Workspace", shortcut: "RSK"},
		{id: "tab:9", title: "9 Blotter <OMS> — Paper Order Execution & Dividend Ledger", category: "Workspace", shortcut: "OMS"},
		{id: "act:order", title: "Stage New Paper Order Ticket (BUY / SELL / SHORT / COVER)", category: "OMS", shortcut: "o"},
		{id: "act:mail", title: "Compose New Desk Mail / Research Memo", category: "Mail", shortcut: "MSG"},
		{id: "act:demo", title: "★ Load Sample Demo Quant Portfolio (Instant Tour)", category: "Onboarding", shortcut: "D"},
		{id: "act:welcome", title: "Open Welcome & Guided Onboarding Launchpad", category: "Onboarding", shortcut: "W"},
		{id: "act:reset", title: "Clear / Reset All Portfolio Accounts & Demo Data", category: "Onboarding", shortcut: "RESET"},
		{id: "act:export", title: "Export Portfolio CSV & Backtest Tearsheet JSON", category: "Quant", shortcut: "E"},
		{id: "act:search", title: "Search Any Stock or ETF on Yahoo Finance", category: "Market", shortcut: "f"},
		{id: "act:add_stock", title: "Add Stock / ETF Position to Portfolio", category: "Portfolio", shortcut: "s"},
		{id: "act:add_acct", title: "Add Bank or Broker Account (1-Click Presets)", category: "Portfolio", shortcut: "a"},
		{id: "act:new_strat", title: "Write New Custom Quant Strategy (DSL)", category: "Quant", shortcut: "n"},
		{id: "act:edit_strat", title: "Edit Active Quant Strategy Rules & Risk", category: "Quant", shortcut: "e"},
		{id: "theme:bloomberg", title: "Theme → Bloomberg Terminal Amber", category: "Theme", shortcut: "t"},
		{id: "theme:tokyo_night", title: "Theme → Tokyo Night", category: "Theme", shortcut: "t"},
		{id: "theme:catppuccin", title: "Theme → Catppuccin Mocha", category: "Theme", shortcut: "t"},
		{id: "theme:rose_pine", title: "Theme → Rosé Pine", category: "Theme", shortcut: "t"},
		{id: "theme:nord", title: "Theme → Nordic Frost", category: "Theme", shortcut: "t"},
		{id: "act:currency", title: "Change Base Currency (Live FX Conversion)", category: "Settings", shortcut: "c"},
		{id: "act:privacy", title: "Toggle Stealth / Privacy Mode ($****)", category: "Settings", shortcut: "p"},
		{id: "act:refresh", title: "Force Sync Market Quotes, Wire & OHLCV Bars", category: "Market", shortcut: "r"},
		{id: "act:help", title: "Show Keyboard & Mouse Shortcuts Reference", category: "Help", shortcut: "?"},
	}
	ti := newTextInput("Type ticker (NVDA, TSLA) or mnemonic (TOP, MSG, RSK, OMS, LAB, DEMO)...", 48, 60, "")
	ti.Focus()
	return modalState{
		kind:            modalCommandPalette,
		inputs:          []textinput.Model{ti},
		paletteBase:     cmds,
		paletteFiltered: cmds,
		paletteIdx:      0,
	}
}

var paperOrderSides = []domain.OrderSide{domain.OrderBuy, domain.OrderSell, domain.OrderShort, domain.OrderCover}
var paperOrderTypes = []domain.OrderType{domain.OrderMarket, domain.OrderLimit}

func newPaperOrderModal(brokers []domain.Account, preferredAcctID int64, prefillSym, stratName string) modalState {
	bIdx := 0
	for i, b := range brokers {
		if b.ID == preferredAcctID {
			bIdx = i
			break
		}
	}
	sym := strings.ToUpper(strings.TrimSpace(prefillSym))
	inSym := newTextInput("e.g. NVDA, SPY, AAPL", 16, 38, sym)
	inQty := newTextInput("e.g. 25 or 1.5", 16, 38, "10")
	inLim := newTextInput("Required for LIMIT orders (e.g. 135.00)", 16, 38, "")
	if stratName == "" {
		stratName = "Manual"
	}
	inStrat := newTextInput("Strategy attribution tag", 38, 38, stratName)

	startField := 3 // Symbol
	if sym != "" {
		startField = 4 // Jump directly to Quantity!
		inQty.Focus()
		inQty.CursorEnd()
	} else {
		inSym.Focus()
	}

	return modalState{
		kind:         modalPaperOrder,
		brokers:      brokers,
		brokerIdx:    bIdx,
		orderSideIdx: 0,
		orderTypeIdx: 0,
		fieldIdx:     startField, // 0=Broker, 1=Side, 2=Type, 3=Sym, 4=Qty, 5=LimitPx, 6=Strategy
		inputs:       []textinput.Model{inSym, inQty, inLim, inStrat},
	}
}

func newDividendModal(prefillSym string) modalState {
	inSym := newTextInput("Ticker symbol (e.g. VOO, AAPL)", 16, 34, strings.ToUpper(strings.TrimSpace(prefillSym)))
	inAmt := newTextInput("Cash dividend per share (e.g. 0.42)", 16, 34, "")
	if inSym.Value() != "" {
		inAmt.Focus()
		return modalState{kind: modalDividend, fieldIdx: 1, inputs: []textinput.Model{inSym, inAmt}}
	}
	inSym.Focus()
	return modalState{kind: modalDividend, fieldIdx: 0, inputs: []textinput.Model{inSym, inAmt}}
}

func newComposeMailModal() modalState {
	inTo := newTextInput("Recipient desk (e.g. Risk Desk, Alpha Research)", 38, 52, "Quant Research Desk")
	inSubj := newTextInput("Memo subject", 72, 52, "")
	inBody := newTextInput("Thesis, trade rationale, or risk note...", 240, 52, "")
	inSubj.Focus()
	return modalState{
		kind:     modalComposeMail,
		fieldIdx: 1,
		inputs:   []textinput.Model{inTo, inSubj, inBody},
	}
}

// newPriceAlertModal builds a one-shot price alert ticket for the active quote.
func newPriceAlertModal(symbol string, lastPrice float64) modalState {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	suggested := ""
	if lastPrice > 0 {
		suggested = decimal.NewFromFloat(lastPrice * 1.02).Round(2).StringFixed(2)
	}
	inTarget := newTextInput("Trigger price (e.g. 150.00)", 18, 34, suggested)
	inNote := newTextInput("Optional thesis or reminder", 80, 52, "")
	inTarget.Focus()
	return modalState{
		kind:        modalPriceAlert,
		alertSymbol: sym,
		alertAbove:  true,
		fieldIdx:    1,
		inputs:      []textinput.Model{inTarget, inNote},
	}
}

func newLotPickerModal(symbol, action string, lots []lotChoice) modalState {
	return modalState{
		kind:      modalLotPicker,
		lotSymbol: symbol,
		lots:      lots,
		lotIdx:    0,
		lotAction: action,
	}
}

func newDeleteModal(kind deleteTargetKind, id int64, label string) modalState {
	return modalState{
		kind:     modalConfirmDelete,
		delKind:  kind,
		delID:    id,
		delLabel: label,
	}
}

func newCurrencyModal(current string) modalState {
	idx := 0
	for i, c := range domain.SupportedCurrencies {
		if strings.EqualFold(c, current) {
			idx = i
			break
		}
	}
	inCcy := newTextInput("3-letter ISO code (e.g. USD)", 3, 32, strings.ToUpper(current))
	inCcy.Focus()
	return modalState{
		kind:   modalCurrency,
		ccyIdx: idx,
		inputs: []textinput.Model{inCcy},
	}
}

func (m *AppModel) searchTickersCmd(query string) tea.Cmd {
	q := strings.TrimSpace(query)
	if len(q) < 2 || m.client == nil {
		return nil
	}
	cl := m.client
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		res, _ := cl.SearchTickers(ctx, q)
		return tickerSearchResultMsg{query: q, results: res}
	}
}

func (m *AppModel) updateModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "esc" {
		if m.modal.kind == modalOnboarding {
			m.modal = modalState{kind: modalNone}
			return m, m.markOnboardedCmd()
		}
		m.modal = modalState{kind: modalNone}
		return m, nil
	}

	switch m.modal.kind {
	case modalOnboarding:
		return m.updateOnboardingModal(key)

	case modalHelp:
		if key == "?" || key == "q" || key == "enter" {
			m.modal = modalState{kind: modalNone}
		}
		return m, nil

	case modalConfirmDelete:
		switch key {
		case "y", "Y", "enter":
			return m.executeConfirmedDelete()
		case "n", "N":
			m.modal = modalState{kind: modalNone}
		}
		return m, nil

	case modalQuickCash:
		if key == "enter" {
			raw := strings.ReplaceAll(strings.TrimSpace(m.modal.inputs[0].Value()), ",", "")
			if raw == "" {
				raw = "0"
			}
			cash, err := decimal.NewFromString(raw)
			if err != nil || cash.IsNegative() {
				m.modal.errMsg = "Cash balance must be a valid non-negative number"
				return m, nil
			}
			acct, ok := m.findAccountByID(m.modal.editID)
			if !ok {
				m.modal.errMsg = "Account not found"
				return m, nil
			}
			m.modal = modalState{kind: modalNone}
			return m, m.mutateAndReloadCmd(
				fmt.Sprintf("Updated %s cash balance to %s", acct.Name, domain.FormatMoney(cash, acct.Currency, m.privacy)),
				func(ctx context.Context) error {
					return m.client.UpdateAccount(ctx, acct.ID, api.UpdateAccountRequest{
						Name:        acct.Name,
						Currency:    acct.Currency,
						CashBalance: cash,
					})
				},
			)
		}
		var cmd tea.Cmd
		m.modal.inputs[0], cmd = m.modal.inputs[0].Update(msg)
		return m, cmd

	case modalCommandPalette:
		return m.updateCommandPalette(msg)

	case modalTickerSearch:
		return m.updateTickerSearchModal(msg)

	case modalStrategyEditor:
		return m.updateStrategyEditorModal(msg)

	case modalLotPicker:
		switch key {
		case "up", "k":
			if m.modal.lotIdx > 0 {
				m.modal.lotIdx--
			}
		case "down", "j":
			if m.modal.lotIdx < len(m.modal.lots)-1 {
				m.modal.lotIdx++
			}
		case "enter":
			if m.modal.lotIdx >= 0 && m.modal.lotIdx < len(m.modal.lots) {
				chosen := m.modal.lots[m.modal.lotIdx]
				if m.modal.lotAction == "delete" {
					label := fmt.Sprintf("%s (%s shares in %s)", chosen.holding.Symbol, domain.FormatShares(chosen.holding.Shares, m.privacy), chosen.accountName)
					m.modal = newDeleteModal(deleteHoldingTarget, chosen.holding.ID, label)
				} else {
					acct, _ := m.findAccountByID(chosen.holding.AccountID)
					m.modal = newEditStockModal(chosen.holding, acct)
				}
			}
		}
		return m, nil

	case modalCurrency:
		switch key {
		case "left", "up":
			m.modal.ccyIdx = (m.modal.ccyIdx - 1 + len(domain.SupportedCurrencies)) % len(domain.SupportedCurrencies)
			m.modal.inputs[0].SetValue(domain.SupportedCurrencies[m.modal.ccyIdx])
			m.modal.inputs[0].CursorEnd()
			return m, nil
		case "right", "down":
			m.modal.ccyIdx = (m.modal.ccyIdx + 1) % len(domain.SupportedCurrencies)
			m.modal.inputs[0].SetValue(domain.SupportedCurrencies[m.modal.ccyIdx])
			m.modal.inputs[0].CursorEnd()
			return m, nil
		case "enter":
			code := strings.ToUpper(strings.TrimSpace(m.modal.inputs[0].Value()))
			if len(code) != 3 {
				m.modal.errMsg = "Currency must be a 3-letter ISO code (e.g. USD, EUR, HKD)"
				return m, nil
			}
			m.modal = modalState{kind: modalNone}
			return m, m.mutateAndReloadCmd(
				fmt.Sprintf("Base currency → %s (syncing FX pairs...)", code),
				func(ctx context.Context) error {
					return m.client.UpdateSettings(ctx, api.UpdateSettingsRequest{BaseCurrency: &code})
				},
			)
		}
		var cmd tea.Cmd
		m.modal.inputs[0], cmd = m.modal.inputs[0].Update(msg)
		return m, cmd

	case modalAccount:
		return m.updateAccountModal(msg)

	case modalStock:
		return m.updateStockModal(msg)

	case modalPaperOrder:
		return m.updatePaperOrderModal(msg)

	case modalDividend:
		return m.updateDividendModal(msg)

	case modalComposeMail:
		return m.updateComposeMailModal(msg)

	case modalPriceAlert:
		return m.updatePriceAlertModal(msg)
	}

	return m, nil
}

func (m *AppModel) updateOnboardingModal(key string) (tea.Model, tea.Cmd) {
	runChoice := func(choice int) (tea.Model, tea.Cmd) {
		m.modal = modalState{kind: modalNone}
		switch choice {
		case 0:
			return m, m.seedDemoCmd()
		case 1:
			m.activeTab = tabPortfolio
			m.portfolioFocus = portFocusAccounts
			m.modal = newAddAccountModal(m.ws.BaseCurrency)
			return m, m.markOnboardedCmd()
		default:
			m.activeTab = tabDiscover
			return m, tea.Batch(m.markOnboardedCmd(), m.fetchWorkspaceCmd())
		}
	}

	switch key {
	case "up", "k":
		m.modal.onboardIdx = (m.modal.onboardIdx + 2) % 3
	case "down", "j", "tab":
		m.modal.onboardIdx = (m.modal.onboardIdx + 1) % 3
	case "1":
		return runChoice(0)
	case "2":
		return runChoice(1)
	case "3":
		return runChoice(2)
	case "enter":
		return runChoice(m.modal.onboardIdx)
	}
	return m, nil
}

func (m *AppModel) updateCommandPalette(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "up", "ctrl+p", "ctrl+k":
		if m.modal.paletteIdx > 0 {
			m.modal.paletteIdx--
		}
		return m, nil
	case "down", "ctrl+n", "ctrl+j", "tab":
		if m.modal.paletteIdx < len(m.modal.paletteFiltered)-1 {
			m.modal.paletteIdx++
		}
		return m, nil
	case "enter":
		if len(m.modal.paletteFiltered) == 0 {
			m.modal = modalState{kind: modalNone}
			return m, nil
		}
		chosen := m.modal.paletteFiltered[m.modal.paletteIdx]
		m.modal = modalState{kind: modalNone}
		return m.executePaletteCommand(chosen.id)
	}

	var cmd tea.Cmd
	m.modal.inputs[0], cmd = m.modal.inputs[0].Update(msg)
	rawQ := strings.TrimSpace(m.modal.inputs[0].Value())
	q := strings.ToLower(rawQ)

	if q == "" {
		m.modal.paletteFiltered = m.modal.paletteBase
	} else {
		var dynamic []paletteCommand

		// Bloomberg <GO> Ticker detection: match catalog or clean ticker pattern (e.g. "nvda", "tsla", "bt nvda")
		tickerCandidate := ""
		upperQ := strings.ToUpper(rawQ)
		if strings.HasPrefix(upperQ, "BT ") && len(upperQ) > 3 {
			tkr := strings.TrimSpace(upperQ[3:])
			dynamic = append(dynamic, paletteCommand{
				id:       "go:bt:" + tkr,
				title:    fmt.Sprintf("%s <BT> — Backtest %s in Quant Lab", tkr, tkr),
				category: "Bloomberg <GO>",
				shortcut: "GO",
			})
		} else {
			catMatches := domain.SearchLocalCatalog(rawQ, 2)
			if len(catMatches) > 0 {
				tickerCandidate = catMatches[0].Symbol
			} else if isLikelyTicker(upperQ) {
				tickerCandidate = upperQ
			}
		}

		if tickerCandidate != "" {
			dynamic = append(dynamic,
				paletteCommand{
					id:       "go:des:" + tickerCandidate,
					title:    fmt.Sprintf("%s <DES> — Open Bloomberg Security Deep-Dive & Candlesticks", tickerCandidate),
					category: "Bloomberg <GO>",
					shortcut: "GO",
				},
				paletteCommand{
					id:       "go:bt:" + tickerCandidate,
					title:    fmt.Sprintf("%s <BT>  — Run Strategy Backtest Tearsheet on %s", tickerCandidate, tickerCandidate),
					category: "Bloomberg <GO>",
					shortcut: "BT",
				},
				paletteCommand{
					id:       "go:buy:" + tickerCandidate,
					title:    fmt.Sprintf("%s <BUY> — Add / Record %s Position in Portfolio", tickerCandidate, tickerCandidate),
					category: "Bloomberg <GO>",
					shortcut: "BUY",
				},
				paletteCommand{
					id:       "go:oms:" + tickerCandidate,
					title:    fmt.Sprintf("%s <OMS> — Stage Paper Order Ticket on %s", tickerCandidate, tickerCandidate),
					category: "Bloomberg <GO>",
					shortcut: "OMS",
				},
				paletteCommand{
					id:       "go:star:" + tickerCandidate,
					title:    fmt.Sprintf("%s <★>   — Toggle %s in Watchlist", tickerCandidate, tickerCandidate),
					category: "Bloomberg <GO>",
					shortcut: "★",
				},
			)
		}

		for _, c := range m.modal.paletteBase {
			if strings.Contains(strings.ToLower(c.title), q) ||
				strings.Contains(strings.ToLower(c.category), q) ||
				strings.EqualFold(c.shortcut, rawQ) {
				dynamic = append(dynamic, c)
			}
		}
		m.modal.paletteFiltered = dynamic
	}
	m.modal.paletteIdx = clampInt(m.modal.paletteIdx, 0, maxInt(0, len(m.modal.paletteFiltered)-1))
	return m, cmd
}

func isLikelyTicker(s string) bool {
	if len(s) < 1 || len(s) > 6 {
		return false
	}
	reserved := map[string]bool{
		"THEME": true, "RESET": true, "EXPORT": true, "DEMO": true, "HELP": true,
		"CASH": true, "PORT": true, "RISK": true, "TOP": true, "MSG": true,
		"RSK": true, "OMS": true, "LAB": true, "DES": true, "OVW": true, "NEWS": true, "MAIL": true,
	}
	if reserved[s] {
		return false
	}
	for _, r := range s {
		if !((r >= 'A' && r <= 'Z') || r == '-' || r == '.') {
			return false
		}
	}
	return true
}

func (m *AppModel) executePaletteCommand(id string) (tea.Model, tea.Cmd) {
	switch {
	case strings.HasPrefix(id, "go:des:"):
		return m.jumpToQuote(strings.TrimPrefix(id, "go:des:"))
	case strings.HasPrefix(id, "go:bt:"):
		return m.jumpToBacktest(strings.TrimPrefix(id, "go:bt:"))
	case strings.HasPrefix(id, "go:buy:"):
		return m.openAddStockWithSymbol(strings.TrimPrefix(id, "go:buy:"))
	case strings.HasPrefix(id, "go:oms:"):
		return m.openPaperOrderWithSymbol(strings.TrimPrefix(id, "go:oms:"))
	case strings.HasPrefix(id, "go:star:"):
		sym := strings.TrimPrefix(id, "go:star:")
		return m, m.toggleWatchlistCmd(sym, sym)
	case id == "tab:1":
		return m.activateTab(tabOverview)
	case id == "tab:2":
		return m.activateTab(tabPortfolio)
	case id == "tab:3":
		return m.activateTab(tabDiscover)
	case id == "tab:4":
		return m.activateTab(tabBacktest)
	case id == "tab:5":
		return m.activateTab(tabQuote)
	case id == "tab:6":
		return m.activateTab(tabNews)
	case id == "tab:7":
		return m.activateTab(tabInbox)
	case id == "tab:8":
		return m.activateTab(tabRisk)
	case id == "tab:9":
		return m.activateTab(tabBlotter)
	case id == "act:order":
		return m.openPaperOrderWithSymbol(m.currentContextSymbol())
	case id == "act:mail":
		m.activeTab = tabInbox
		m.modal = newComposeMailModal()
	case id == "act:demo":
		return m, m.seedDemoCmd()
	case id == "act:welcome":
		m.modal = newOnboardingModal()
	case id == "act:reset":
		m.modal = newDeleteModal(resetPortfolioTarget, 0, "ALL Accounts, Holdings & Net Worth Snapshots")
	case id == "act:export":
		return m, m.exportWorkspaceCmd()
	case id == "act:search":
		target := "quote"
		if m.activeTab == tabBacktest {
			target = "backtest"
		} else if m.activeTab == tabDiscover {
			target = "discover"
		}
		m.modal = newTickerSearchModal(target)
	case id == "act:add_stock":
		return m.openAddStockWithSymbol("")
	case id == "act:add_acct":
		m.modal = newAddAccountModal(m.ws.BaseCurrency)
	case id == "act:new_strat":
		m.activeTab = tabBacktest
		m.modal = newStrategyEditorModal(domain.QuantStrategy{}, false)
	case id == "act:edit_strat":
		m.activeTab = tabBacktest
		if st, ok := m.activeStrategy(); ok {
			m.modal = newStrategyEditorModal(st, true)
		}
	case strings.HasPrefix(id, "theme:"):
		return m, m.applyThemeCmd(strings.TrimPrefix(id, "theme:"))
	case id == "act:currency":
		m.modal = newCurrencyModal(m.ws.BaseCurrency)
	case id == "act:privacy":
		m.privacy = !m.privacy
	case id == "act:refresh":
		return m, m.forceServerRefreshCmd()
	case id == "act:help":
		m.modal = modalState{kind: modalHelp}
	}
	return m, nil
}

func (m *AppModel) updateTickerSearchModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "up", "ctrl+p":
		if m.modal.searchIdx > 0 {
			m.modal.searchIdx--
		}
		return m, nil
	case "down", "ctrl+n", "tab":
		if m.modal.searchIdx < len(m.modal.searchResults)-1 {
			m.modal.searchIdx++
		}
		return m, nil
	case "ctrl+s":
		sym := m.selectedSearchSymbol()
		if sym != "" {
			m.modal = modalState{kind: modalNone}
			return m.openAddStockWithSymbol(sym)
		}
		return m, nil
	case "ctrl+w":
		if m.modal.searchIdx >= 0 && m.modal.searchIdx < len(m.modal.searchResults) {
			it := m.modal.searchResults[m.modal.searchIdx]
			return m, m.toggleWatchlistCmd(it.Symbol, it.Name)
		}
		return m, nil
	case "enter":
		sym := m.selectedSearchSymbol()
		if sym == "" {
			return m, nil
		}
		name := sym
		if m.modal.searchIdx >= 0 && m.modal.searchIdx < len(m.modal.searchResults) {
			name = m.modal.searchResults[m.modal.searchIdx].Name
		}
		target := m.modal.searchTarget
		m.modal = modalState{kind: modalNone}
		ensureCmd := m.ensureTickerCmd(sym, name)
		switch target {
		case "backtest":
			_, jmpCmd := m.jumpToBacktest(sym)
			return m, tea.Batch(ensureCmd, jmpCmd)
		case "discover":
			m.activeTab = tabDiscover
			m.discoverCatIdx = 0
			m.setStatus(fmt.Sprintf("Added %s to Discover Screener — syncing OHLCV...", sym))
			return m, tea.Batch(ensureCmd, m.fetchWorkspaceCmd())
		default:
			_, jmpCmd := m.jumpToQuote(sym)
			return m, tea.Batch(ensureCmd, jmpCmd)
		}
	}

	var cmd tea.Cmd
	m.modal.inputs[0], cmd = m.modal.inputs[0].Update(msg)
	q := strings.TrimSpace(m.modal.inputs[0].Value())
	if q != m.modal.lastQuery {
		m.modal.lastQuery = q
		m.modal.searchResults = domain.SearchLocalCatalog(q, 8)
		m.modal.searchIdx = 0
		return m, tea.Batch(cmd, m.searchTickersCmd(q))
	}
	return m, cmd
}

func (m *AppModel) selectedSearchSymbol() string {
	if m.modal.searchIdx >= 0 && m.modal.searchIdx < len(m.modal.searchResults) {
		return m.modal.searchResults[m.modal.searchIdx].Symbol
	}
	return strings.ToUpper(strings.TrimSpace(m.modal.inputs[0].Value()))
}

func (m *AppModel) updateStrategyEditorModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	totalFields := len(m.modal.inputs)

	focusField := func() {
		for i := range m.modal.inputs {
			if i == m.modal.fieldIdx {
				m.modal.inputs[i].Focus()
			} else {
				m.modal.inputs[i].Blur()
			}
		}
	}

	switch key {
	case "tab", "down":
		m.modal.fieldIdx = (m.modal.fieldIdx + 1) % totalFields
		focusField()
		return m, nil
	case "shift+tab", "up":
		m.modal.fieldIdx = (m.modal.fieldIdx - 1 + totalFields) % totalFields
		focusField()
		return m, nil
	case "enter":
		return m.submitStrategyEditorModal()
	}

	var cmd tea.Cmd
	m.modal.inputs[m.modal.fieldIdx], cmd = m.modal.inputs[m.modal.fieldIdx].Update(msg)
	return m, cmd
}

func (m *AppModel) submitStrategyEditorModal() (tea.Model, tea.Cmd) {
	name := strings.TrimSpace(m.modal.inputs[0].Value())
	desc := strings.TrimSpace(m.modal.inputs[1].Value())
	entry := strings.TrimSpace(m.modal.inputs[2].Value())
	exit := strings.TrimSpace(m.modal.inputs[3].Value())
	slRaw := strings.TrimSpace(m.modal.inputs[4].Value())
	tpRaw := strings.TrimSpace(m.modal.inputs[5].Value())
	feeRaw := strings.TrimSpace(m.modal.inputs[6].Value())
	capRaw := strings.ReplaceAll(strings.TrimSpace(m.modal.inputs[7].Value()), ",", "")

	if name == "" {
		m.modal.errMsg = "Strategy name is required"
		return m, nil
	}
	// Instant client-side syntax pre-check + authoritative server validation
	if err := quant.ValidateRule(entry); err != nil {
		m.modal.errMsg = "Entry Rule DSL: " + err.Error()
		return m, nil
	}
	if err := quant.ValidateRule(exit); err != nil {
		m.modal.errMsg = "Exit Rule DSL: " + err.Error()
		return m, nil
	}

	parseOpt := func(s string, def float64) (float64, error) {
		if s == "" {
			return def, nil
		}
		v, err := strconv.ParseFloat(s, 64)
		if err != nil || v < 0 {
			return 0, fmt.Errorf("must be a non-negative number")
		}
		return v, nil
	}
	sl, err := parseOpt(slRaw, 0)
	if err != nil {
		m.modal.errMsg = "Stop Loss %: " + err.Error()
		return m, nil
	}
	tp, err := parseOpt(tpRaw, 0)
	if err != nil {
		m.modal.errMsg = "Take Profit %: " + err.Error()
		return m, nil
	}
	fee, err := parseOpt(feeRaw, 5)
	if err != nil {
		m.modal.errMsg = "Fee bps: " + err.Error()
		return m, nil
	}
	capVal, err := parseOpt(capRaw, 10000)
	if err != nil || capVal <= 0 {
		m.modal.errMsg = "Initial Capital must be > 0"
		return m, nil
	}

	payload := domain.QuantStrategy{
		ID:             m.modal.stratID,
		Name:           name,
		Description:    desc,
		EntryRule:      entry,
		ExitRule:       exit,
		StopLossPct:    sl,
		TakeProfitPct:  tp,
		FeeBps:         fee,
		InitialCapital: capVal,
		IsBuiltin:      m.modal.stratBuiltin,
	}

	m.modal = modalState{kind: modalNone}
	return m, m.saveStrategyCmd(payload)
}

func (m *AppModel) updateAccountModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	totalFields := 5
	if m.modal.isEdit {
		totalFields = 3
	}

	focusInputs := func() {
		for i := range m.modal.inputs {
			m.modal.inputs[i].Blur()
		}
		inIdx := m.accountInputIndex(m.modal.fieldIdx)
		if inIdx >= 0 {
			m.modal.inputs[inIdx].Focus()
		}
	}

	applyPreset := func() {
		p := domain.PopularAccountPresets[m.modal.presetIdx]
		m.modal.inputs[0].SetValue(p.Name)
		m.modal.inputs[0].CursorEnd()
		m.modal.acctType = p.Type
		m.modal.inputs[1].SetValue(p.Currency)
	}

	switch key {
	case "tab", "down":
		m.modal.fieldIdx = (m.modal.fieldIdx + 1) % totalFields
		focusInputs()
		return m, nil
	case "shift+tab", "up":
		m.modal.fieldIdx = (m.modal.fieldIdx - 1 + totalFields) % totalFields
		focusInputs()
		return m, nil
	case "ctrl+n":
		if !m.modal.isEdit {
			m.modal.presetIdx = (m.modal.presetIdx + 1) % len(domain.PopularAccountPresets)
			applyPreset()
			return m, nil
		}
	case "ctrl+p":
		if !m.modal.isEdit {
			m.modal.presetIdx = (m.modal.presetIdx - 1 + len(domain.PopularAccountPresets)) % len(domain.PopularAccountPresets)
			applyPreset()
			return m, nil
		}
	case "left":
		if !m.modal.isEdit && m.modal.fieldIdx == 0 {
			m.modal.presetIdx = (m.modal.presetIdx - 1 + len(domain.PopularAccountPresets)) % len(domain.PopularAccountPresets)
			applyPreset()
			return m, nil
		}
		if !m.modal.isEdit && m.modal.fieldIdx == 2 {
			m.toggleModalAcctType()
			return m, nil
		}
	case "right", " ":
		if !m.modal.isEdit && m.modal.fieldIdx == 0 {
			m.modal.presetIdx = (m.modal.presetIdx + 1) % len(domain.PopularAccountPresets)
			applyPreset()
			return m, nil
		}
		if !m.modal.isEdit && m.modal.fieldIdx == 2 {
			m.toggleModalAcctType()
			return m, nil
		}
	case "enter":
		return m.submitAccountModal()
	}

	inIdx := m.accountInputIndex(m.modal.fieldIdx)
	if inIdx >= 0 {
		var cmd tea.Cmd
		m.modal.inputs[inIdx], cmd = m.modal.inputs[inIdx].Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *AppModel) toggleModalAcctType() {
	if m.modal.acctType == domain.AccountBroker {
		m.modal.acctType = domain.AccountBank
	} else {
		m.modal.acctType = domain.AccountBroker
	}
}

func (m *AppModel) accountInputIndex(fieldIdx int) int {
	if m.modal.isEdit {
		return fieldIdx
	}
	switch fieldIdx {
	case 1:
		return 0
	case 3:
		return 1
	case 4:
		return 2
	default:
		return -1
	}
}

func (m *AppModel) submitAccountModal() (tea.Model, tea.Cmd) {
	name := strings.TrimSpace(m.modal.inputs[0].Value())
	ccy := strings.ToUpper(strings.TrimSpace(m.modal.inputs[1].Value()))
	cashRaw := strings.ReplaceAll(strings.TrimSpace(m.modal.inputs[2].Value()), ",", "")
	if cashRaw == "" {
		cashRaw = "0"
	}
	cash, err := decimal.NewFromString(cashRaw)
	if err != nil || cash.IsNegative() {
		m.modal.errMsg = "Cash balance must be a valid non-negative number"
		return m, nil
	}
	if name == "" {
		m.modal.errMsg = "Account name is required"
		return m, nil
	}
	if len(ccy) != 3 {
		m.modal.errMsg = "Currency must be a 3-letter ISO code"
		return m, nil
	}

	isEdit := m.modal.isEdit
	editID := m.modal.editID
	acctType := m.modal.acctType
	m.modal = modalState{kind: modalNone}

	if isEdit {
		return m, m.mutateAndReloadCmd(
			fmt.Sprintf("Updated account %s", name),
			func(ctx context.Context) error {
				return m.client.UpdateAccount(ctx, editID, api.UpdateAccountRequest{
					Name:        name,
					Currency:    ccy,
					CashBalance: cash,
				})
			},
		)
	}

	return m, m.mutateAndReloadCmd(
		fmt.Sprintf("Created %s account %s (%s)", acctType, name, ccy),
		func(ctx context.Context) error {
			_, err := m.client.CreateAccount(ctx, api.CreateAccountRequest{
				Name:        name,
				Type:        acctType,
				Currency:    ccy,
				CashBalance: cash,
			})
			return err
		},
	)
}

func (m *AppModel) updateStockModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	totalFields := 4
	if m.modal.isEdit {
		totalFields = 2
	}

	focusInputs := func() {
		for i := range m.modal.inputs {
			m.modal.inputs[i].Blur()
		}
		inIdx := m.stockInputIndex(m.modal.fieldIdx)
		if inIdx >= 0 {
			m.modal.inputs[inIdx].Focus()
		}
	}

	if !m.modal.isEdit && m.modal.fieldIdx == 1 && len(m.modal.searchResults) > 0 {
		switch key {
		case "ctrl+n":
			m.modal.searchIdx = (m.modal.searchIdx + 1) % len(m.modal.searchResults)
			m.modal.inputs[0].SetValue(m.modal.searchResults[m.modal.searchIdx].Symbol)
			m.modal.inputs[0].CursorEnd()
			return m, nil
		case "ctrl+p":
			m.modal.searchIdx = (m.modal.searchIdx - 1 + len(m.modal.searchResults)) % len(m.modal.searchResults)
			m.modal.inputs[0].SetValue(m.modal.searchResults[m.modal.searchIdx].Symbol)
			m.modal.inputs[0].CursorEnd()
			return m, nil
		}
	}

	switch key {
	case "tab", "down":
		if !m.modal.isEdit && m.modal.fieldIdx == 1 && len(m.modal.searchResults) > 0 {
			typed := strings.ToUpper(strings.TrimSpace(m.modal.inputs[0].Value()))
			top := m.modal.searchResults[m.modal.searchIdx].Symbol
			if typed != "" && len(typed) > 4 && !strings.EqualFold(typed, top) {
				m.modal.inputs[0].SetValue(top)
			}
		}
		m.modal.fieldIdx = (m.modal.fieldIdx + 1) % totalFields
		focusInputs()
		return m, nil
	case "shift+tab", "up":
		m.modal.fieldIdx = (m.modal.fieldIdx - 1 + totalFields) % totalFields
		focusInputs()
		return m, nil
	case "left":
		if !m.modal.isEdit && m.modal.fieldIdx == 0 && len(m.modal.brokers) > 0 {
			m.modal.brokerIdx = (m.modal.brokerIdx - 1 + len(m.modal.brokers)) % len(m.modal.brokers)
			return m, nil
		}
	case "right", " ":
		if !m.modal.isEdit && m.modal.fieldIdx == 0 && len(m.modal.brokers) > 0 {
			m.modal.brokerIdx = (m.modal.brokerIdx + 1) % len(m.modal.brokers)
			return m, nil
		}
	case "enter":
		return m.submitStockModal()
	}

	inIdx := m.stockInputIndex(m.modal.fieldIdx)
	if inIdx >= 0 {
		var cmd tea.Cmd
		m.modal.inputs[inIdx], cmd = m.modal.inputs[inIdx].Update(msg)
		if !m.modal.isEdit && inIdx == 0 {
			q := strings.TrimSpace(m.modal.inputs[0].Value())
			if q != m.modal.lastQuery {
				m.modal.lastQuery = q
				m.modal.searchResults = domain.SearchLocalCatalog(q, 6)
				m.modal.searchIdx = 0
				return m, tea.Batch(cmd, m.searchTickersCmd(q))
			}
		}
		return m, cmd
	}
	return m, nil
}

func (m *AppModel) stockInputIndex(fieldIdx int) int {
	if m.modal.isEdit {
		return fieldIdx + 1
	}
	return fieldIdx - 1
}

func (m *AppModel) submitStockModal() (tea.Model, tea.Cmd) {
	sym := strings.ToUpper(strings.TrimSpace(m.modal.inputs[0].Value()))
	if !m.modal.isEdit && len(m.modal.searchResults) > 0 {
		exactMatch := false
		for _, r := range m.modal.searchResults {
			if strings.EqualFold(r.Symbol, sym) {
				exactMatch = true
				break
			}
		}
		if !exactMatch && (strings.Contains(sym, " ") || len(sym) > 5) {
			sym = m.modal.searchResults[m.modal.searchIdx].Symbol
		}
	}

	sharesRaw := strings.ReplaceAll(strings.TrimSpace(m.modal.inputs[1].Value()), ",", "")
	costRaw := strings.ReplaceAll(strings.TrimSpace(m.modal.inputs[2].Value()), ",", "")

	if !m.modal.isEdit && sym == "" {
		m.modal.errMsg = "Ticker symbol is required (e.g. NVDA, VOO)"
		return m, nil
	}
	shares, err := decimal.NewFromString(sharesRaw)
	if err != nil || !shares.IsPositive() {
		m.modal.errMsg = "Shares must be a positive number (fractional allowed, e.g. 1.254)"
		return m, nil
	}

	var avgCostPtr *decimal.Decimal
	if costRaw != "" {
		c, err := decimal.NewFromString(costRaw)
		if err != nil || c.IsNegative() {
			m.modal.errMsg = "Average cost must be non-negative or left blank"
			return m, nil
		}
		avgCostPtr = &c
	}

	isEdit := m.modal.isEdit
	editID := m.modal.editID
	broker := m.modal.brokers[m.modal.brokerIdx]
	m.modal = modalState{kind: modalNone}

	if isEdit {
		return m, m.mutateAndReloadCmd(
			fmt.Sprintf("Updated %s (%s shares)", sym, domain.FormatShares(shares, m.privacy)),
			func(ctx context.Context) error {
				return m.client.UpdateHolding(ctx, editID, api.UpdateHoldingRequest{
					Shares:  shares,
					AvgCost: avgCostPtr,
				})
			},
		)
	}

	return m, m.mutateAndReloadCmd(
		fmt.Sprintf("Recorded %s (%s shares) in %s — server syncing market data...", sym, domain.FormatShares(shares, m.privacy), broker.Name),
		func(ctx context.Context) error {
			_, err := m.client.UpsertHolding(ctx, api.UpsertHoldingRequest{
				AccountID: broker.ID,
				Symbol:    sym,
				Shares:    shares,
				AvgCost:   avgCostPtr,
			})
			return err
		},
	)
}

func (m *AppModel) executeConfirmedDelete() (tea.Model, tea.Cmd) {
	delKind := m.modal.delKind
	id := m.modal.delID
	label := m.modal.delLabel
	m.modal = modalState{kind: modalNone}

	switch delKind {
	case deleteAccountTarget:
		if m.filterAccountID == id {
			m.filterAccountID = 0
			m.accountCursor = 0
		}
		return m, m.mutateAndReloadCmd(
			fmt.Sprintf("Deleted account %s", label),
			func(ctx context.Context) error { return m.client.DeleteAccount(ctx, id) },
		)
	case deleteHoldingTarget:
		return m, m.mutateAndReloadCmd(
			fmt.Sprintf("Removed holding %s", label),
			func(ctx context.Context) error { return m.client.DeleteHolding(ctx, id) },
		)
	case deleteStrategyTarget:
		return m, m.mutateAndReloadCmd(
			fmt.Sprintf("Deleted custom strategy %s", label),
			func(ctx context.Context) error { return m.client.DeleteStrategy(ctx, id) },
		)
	case resetPortfolioTarget:
		m.filterAccountID = 0
		m.accountCursor = 0
		return m, m.mutateAndReloadCmd(
			"Cleared all portfolio accounts, holdings, and net worth snapshots",
			func(ctx context.Context) error { return m.client.ResetPortfolio(ctx) },
		)
	}
	return m, nil
}

func (m *AppModel) renderModal() string {
	s := m.styles
	var lines []string
	modalW := minInt(76, maxInt(48, m.width-6))

	labelStyle := func(focused bool) lipgloss.Style {
		if focused {
			return s.InputFocused
		}
		return s.InputBlurred
	}

	switch m.modal.kind {
	case modalOnboarding:
		lines = append(lines,
			s.Brand.Render(" MYRIDA QUANT WORKSTATION "),
			"",
			s.Bold.Render("Welcome! How would you like to get started?"),
			s.Muted.Render("Connected to local server daemon • 100% private local SQLite storage • Zero real-money trading risk"),
			"",
		)
		choices := []struct {
			key   string
			title string
			desc  string
		}{
			{
				"1",
				"★ Instant Tour — Load Sample Quant Portfolio (Recommended for First Look)",
				"  Populates IBKR, Fidelity, Chase & HSBC + NVDA, VOO, MSFT, AAPL, QQQ, GLD so all charts, VaR/Beta & backtests shine immediately. (Clear anytime via /reset)",
			},
			{
				"2",
				"+ Guided Setup — Add Your First Real Bank or Broker Account (30 Seconds)",
				"  1-click presets for IBKR, Fidelity, Schwab, Robinhood, Chase, HSBC & Wise with multi-currency live FX.",
			},
			{
				"3",
				"→ Market Terminal First — Explore Stock Screener, Candlesticks & Backtester",
				"  Jump straight into live stock recommendations, Bloomberg <DES> quotes, and writing Quant DSL strategies.",
			},
		}
		for i, ch := range choices {
			hdr := fmt.Sprintf(" [%s] %s ", ch.key, ch.title)
			if i == m.modal.onboardIdx {
				lines = append(lines, s.RowCursor.Render("▸"+hdr))
			} else {
				lines = append(lines, s.Bold.Render(" "+hdr))
			}
			lines = append(lines, s.Secondary.Render(ch.desc), "")
		}
		lines = append(lines, s.Muted.Render("↑/↓ or 1/2/3: Choose  •  Enter: Launch  •  Esc: Dismiss"))

	case modalCommandPalette:
		lines = append(lines,
			s.ModalTitle.Render("Bloomberg <GO> Omnibox & Command Palette"),
			s.Muted.Render("Tip: Type any ticker (e.g. NVDA, TSLA, SPY) for instant <DES>, <BT>, <BUY> actions!"),
			"",
			m.modal.inputs[0].View(),
			"",
		)
		maxShow := minInt(11, len(m.modal.paletteFiltered))
		start := 0
		if m.modal.paletteIdx >= maxShow {
			start = m.modal.paletteIdx - maxShow + 1
		}
		for i := start; i < minInt(len(m.modal.paletteFiltered), start+maxShow); i++ {
			c := m.modal.paletteFiltered[i]
			row := fmt.Sprintf(" %-54s [%s]", truncateWidth(c.title, 54), c.shortcut)
			if i == m.modal.paletteIdx {
				lines = append(lines, s.RowCursor.Render("▸"+row))
			} else {
				lines = append(lines, " "+row)
			}
		}
		if len(m.modal.paletteFiltered) == 0 {
			lines = append(lines, s.Muted.Render("  No matching commands."))
		}
		lines = append(lines, "", s.Muted.Render("↑/↓ or Tab: Select  •  Enter: <GO>  •  Esc: Close"))

	case modalTickerSearch:
		targetDesc := "Open <DES> Quote"
		if m.modal.searchTarget == "backtest" {
			targetDesc = "Backtest in Quant Lab"
		} else if m.modal.searchTarget == "discover" {
			targetDesc = "Inspect in Screener"
		}
		lines = append(lines, s.ModalTitle.Render("Yahoo Finance Live Stock & ETF Search"), "")
		lines = append(lines, m.modal.inputs[0].View(), "")
		for i, it := range m.modal.searchResults {
			_, star := m.ws.Watchlist[it.Symbol]
			starMark := " "
			if star {
				starMark = "★"
			}
			row := fmt.Sprintf(" %s %-7s %-34s %s", starMark, it.Symbol, truncateWidth(it.Name, 34), it.Type)
			if i == m.modal.searchIdx {
				lines = append(lines, s.RowCursor.Render("▸"+row))
			} else {
				lines = append(lines, " "+row)
			}
		}
		lines = append(lines, "",
			s.Muted.Render(fmt.Sprintf("Enter: %s  •  Ctrl+S: Buy/Record  •  Ctrl+W: Watchlist ★  •  Esc: Close", targetDesc)),
		)

	case modalStrategyEditor:
		title := "Write New Quant Strategy (DSL)"
		if m.modal.isEdit {
			title = "Edit Quant Strategy Rules & Risk"
		}
		lines = append(lines, s.ModalTitle.Render(title), "")
		lines = append(lines, labelStyle(m.modal.fieldIdx == 0).Render("Strategy Name"))
		lines = append(lines, m.modal.inputs[0].View())
		lines = append(lines, labelStyle(m.modal.fieldIdx == 1).Render("Thesis / Description"))
		lines = append(lines, m.modal.inputs[1].View(), "")

		lines = append(lines, labelStyle(m.modal.fieldIdx == 2).Render("Entry Rule (Boolean DSL)"))
		lines = append(lines, m.modal.inputs[2].View())
		lines = append(lines, labelStyle(m.modal.fieldIdx == 3).Render("Exit Rule (Boolean DSL)"))
		lines = append(lines, m.modal.inputs[3].View(), "")

		riskRow1 := fmt.Sprintf("%s %s    %s %s",
			labelStyle(m.modal.fieldIdx == 4).Render("Stop Loss %:"), m.modal.inputs[4].View(),
			labelStyle(m.modal.fieldIdx == 5).Render("Take Profit %:"), m.modal.inputs[5].View(),
		)
		riskRow2 := fmt.Sprintf("%s %s    %s %s",
			labelStyle(m.modal.fieldIdx == 6).Render("Fee (bps):  "), m.modal.inputs[6].View(),
			labelStyle(m.modal.fieldIdx == 7).Render("Capital ($):  "), m.modal.inputs[7].View(),
		)
		lines = append(lines, riskRow1, riskRow2, "")
		lines = append(lines, s.Muted.Render("Indicators: sma(n) ema(n) rsi(14) roc(20) atr(14) vol_sma(20) macd() macd_signal()"))
		lines = append(lines, s.Muted.Render("Bands/Cross: bb_lower(20,2) bb_upper(20,2) prev_highest(20) prev_lowest(10) cross_up(a,b) cross_down(a,b)"))
		if m.modal.errMsg != "" {
			lines = append(lines, "", s.ErrorText.Render("⚠ "+m.modal.errMsg))
		}
		lines = append(lines, "", s.Muted.Render("Tab/↑↓: Next Field  •  Enter: Server-Validate & Save  •  Esc: Cancel"))

	case modalQuickCash:
		lines = append(lines, s.ModalTitle.Render("Quick Cash Balance Update"), "")
		lines = append(lines, s.Secondary.Render("Account: "+m.modal.delLabel), "")
		lines = append(lines, m.modal.inputs[0].View())
		if m.modal.errMsg != "" {
			lines = append(lines, "", s.ErrorText.Render("⚠ "+m.modal.errMsg))
		}
		lines = append(lines, "", s.Muted.Render("Enter: Save Immediately  •  Esc: Cancel"))

	case modalAccount:
		title := "Add Bank or Broker Account"
		if m.modal.isEdit {
			title = "Edit Account"
		}
		lines = append(lines, s.ModalTitle.Render(title), "")

		if !m.modal.isEdit {
			var presetChips []string
			for i, p := range domain.PopularAccountPresets {
				if i == m.modal.presetIdx {
					presetChips = append(presetChips, s.PillActive.Render(p.Name))
				} else {
					presetChips = append(presetChips, s.Muted.Render(p.Name))
				}
			}
			lines = append(lines, labelStyle(m.modal.fieldIdx == 0).Render("1-Click Popular Presets (Ctrl+N/P or ←/→ here)"))
			lines = append(lines, strings.Join(presetChips, "  "), "")

			lines = append(lines, labelStyle(m.modal.fieldIdx == 1).Render("Account Name"))
			lines = append(lines, m.modal.inputs[0].View(), "")

			brokerOpt := s.PillInactive.Render(" BROKER ")
			bankOpt := s.PillInactive.Render(" BANK ")
			if m.modal.acctType == domain.AccountBroker {
				brokerOpt = s.PillActive.Render(" BROKER (Stocks + Cash) ")
			} else {
				bankOpt = s.PillActive.Render(" BANK (Cash Only) ")
			}
			lines = append(lines, labelStyle(m.modal.fieldIdx == 2).Render("Account Type (←/→ to switch)"))
			lines = append(lines, lipgloss.JoinHorizontal(lipgloss.Center, brokerOpt, " ", bankOpt), "")

			lines = append(lines, labelStyle(m.modal.fieldIdx == 3).Render("Currency (USD, EUR, HKD, JPY, GBP, CAD, SGD...)"))
			lines = append(lines, m.modal.inputs[1].View(), "")

			lines = append(lines, labelStyle(m.modal.fieldIdx == 4).Render("Cash Balance"))
			lines = append(lines, m.modal.inputs[2].View())
		} else {
			lines = append(lines, labelStyle(m.modal.fieldIdx == 0).Render("Account Name"))
			lines = append(lines, m.modal.inputs[0].View(), "")
			lines = append(lines, s.Muted.Render(fmt.Sprintf("Type: %s", m.modal.acctType)), "")
			lines = append(lines, labelStyle(m.modal.fieldIdx == 1).Render("Currency (ISO-4217)"))
			lines = append(lines, m.modal.inputs[1].View(), "")
			lines = append(lines, labelStyle(m.modal.fieldIdx == 2).Render("Cash Balance"))
			lines = append(lines, m.modal.inputs[2].View())
		}
		if m.modal.errMsg != "" {
			lines = append(lines, "", s.ErrorText.Render("⚠ "+m.modal.errMsg))
		}
		lines = append(lines, "", s.Muted.Render("Tab/↑↓: Next Field  •  Ctrl+N: Next Preset  •  Enter: Save  •  Esc: Cancel"))

	case modalStock:
		title := "Add Stock / ETF Position"
		if m.modal.isEdit {
			title = fmt.Sprintf("Edit %s Position", m.modal.inputs[0].Value())
		}
		lines = append(lines, s.ModalTitle.Render(title), "")

		if !m.modal.isEdit {
			b := m.modal.brokers[m.modal.brokerIdx]
			selector := fmt.Sprintf("◂ %s (%s) [%d/%d] ▸", b.Name, b.Currency, m.modal.brokerIdx+1, len(m.modal.brokers))
			lines = append(lines, labelStyle(m.modal.fieldIdx == 0).Render("Broker Account (←/→ to cycle)"))
			lines = append(lines, s.Bold.Render(selector), "")

			lines = append(lines, labelStyle(m.modal.fieldIdx == 1).Render("Ticker or Company Search (Ctrl+N/P to pick suggestion)"))
			lines = append(lines, m.modal.inputs[0].View())
			if len(m.modal.searchResults) > 0 && m.modal.fieldIdx == 1 {
				maxSug := minInt(4, len(m.modal.searchResults))
				for i := 0; i < maxSug; i++ {
					it := m.modal.searchResults[i]
					sug := fmt.Sprintf("   %-7s %s", it.Symbol, truncateWidth(it.Name, 36))
					if i == m.modal.searchIdx {
						lines = append(lines, s.Accent.Render(" ▸"+sug[2:]))
					} else {
						lines = append(lines, s.Muted.Render(sug))
					}
				}
			}
			lines = append(lines, "")

			lines = append(lines, labelStyle(m.modal.fieldIdx == 2).Render("Shares (fractional supported, e.g. 1.254)"))
			lines = append(lines, m.modal.inputs[1].View(), "")

			lines = append(lines, labelStyle(m.modal.fieldIdx == 3).Render("Average Cost / Share (optional — leave blank for N/A)"))
			lines = append(lines, m.modal.inputs[2].View())
		} else {
			b := m.modal.brokers[0]
			lines = append(lines, s.Muted.Render(fmt.Sprintf("Broker: %s  •  Symbol: %s", b.Name, m.modal.inputs[0].Value())), "")
			lines = append(lines, labelStyle(m.modal.fieldIdx == 0).Render("Shares (fractional supported)"))
			lines = append(lines, m.modal.inputs[1].View(), "")
			lines = append(lines, labelStyle(m.modal.fieldIdx == 1).Render("Average Cost / Share (optional)"))
			lines = append(lines, m.modal.inputs[2].View())
		}
		if m.modal.errMsg != "" {
			lines = append(lines, "", s.ErrorText.Render("⚠ "+m.modal.errMsg))
		}
		lines = append(lines, "", s.Muted.Render("Tab/↑↓: Next Field  •  Ctrl+N: Pick Match  •  Enter: Save  •  Esc: Cancel"))

	case modalLotPicker:
		verb := "Edit"
		if m.modal.lotAction == "delete" {
			verb = "Delete"
		}
		lines = append(lines, s.ModalTitle.Render(fmt.Sprintf("Select %s Broker Lot to %s", m.modal.lotSymbol, verb)), "")
		for i, item := range m.modal.lots {
			costDesc := "Avg Cost: —"
			if item.holding.AvgCost != nil {
				costDesc = "Avg Cost: " + domain.FormatMoney(*item.holding.AvgCost, "USD", m.privacy)
			}
			row := fmt.Sprintf(" %s — %s shares (%s) ",
				item.accountName,
				domain.FormatShares(item.holding.Shares, m.privacy),
				costDesc,
			)
			if i == m.modal.lotIdx {
				lines = append(lines, s.RowCursor.Render("▸"+row))
			} else {
				lines = append(lines, " "+row)
			}
		}
		lines = append(lines, "", s.Muted.Render("j/k or ↑/↓: Select  •  Enter: Confirm  •  Esc: Cancel"))

	case modalConfirmDelete:
		lines = append(lines, s.ModalTitle.Render("Confirm Action"), "")
		lines = append(lines, fmt.Sprintf("Delete %s?", s.Bold.Render(m.modal.delLabel)))
		if m.modal.delKind == deleteAccountTarget {
			lines = append(lines, s.Muted.Render("All holdings inside this account will also be removed."))
		} else if m.modal.delKind == resetPortfolioTarget {
			lines = append(lines, s.Muted.Render("Your saved custom Quant Strategies and Watchlist ★ will be preserved."))
		}
		if m.modal.errMsg != "" {
			lines = append(lines, "", s.ErrorText.Render("⚠ "+m.modal.errMsg))
		}
		lines = append(lines, "", s.Muted.Render("[y / Enter] Confirm  •  [n / Esc] Cancel"))

	case modalCurrency:
		lines = append(lines, s.ModalTitle.Render("Set Base Currency"), "")
		lines = append(lines, s.Muted.Render("All accounts, stocks, and net worth totals auto-convert to this currency."), "")
		lines = append(lines, m.modal.inputs[0].View(), "")
		var pills []string
		for i, c := range domain.SupportedCurrencies {
			if strings.EqualFold(c, strings.TrimSpace(m.modal.inputs[0].Value())) || i == m.modal.ccyIdx {
				pills = append(pills, s.PillActive.Render(c))
			} else {
				pills = append(pills, s.Muted.Render(c))
			}
		}
		lines = append(lines, strings.Join(pills[:6], "  "))
		lines = append(lines, strings.Join(pills[6:], "  "))
		if m.modal.errMsg != "" {
			lines = append(lines, "", s.ErrorText.Render("⚠ "+m.modal.errMsg))
		}
		lines = append(lines, "", s.Muted.Render("←/→: Cycle Presets or Type Code  •  Enter: Apply  •  Esc: Cancel"))

	case modalPaperOrder:
		b := m.modal.brokers[m.modal.brokerIdx]
		lines = append(lines, s.ModalTitle.Render("Stage Paper Execution Order Ticket (<OMS>)"), "")
		lines = append(lines, labelStyle(m.modal.fieldIdx == 0).Render("Broker Account (←/→)"))
		lines = append(lines, s.Bold.Render(fmt.Sprintf("◂ %s (%s · Cash %s) ▸",
			b.Name, b.Currency, domain.FormatMoney(b.CashBalance, b.Currency, m.privacy))), "")

		var sidePills []string
		for i, sd := range paperOrderSides {
			if i == m.modal.orderSideIdx {
				sidePills = append(sidePills, s.PillActive.Render(string(sd)))
			} else {
				sidePills = append(sidePills, s.PillInactive.Render(string(sd)))
			}
		}
		var typePills []string
		for i, tp := range paperOrderTypes {
			if i == m.modal.orderTypeIdx {
				typePills = append(typePills, s.PillActive.Render(string(tp)))
			} else {
				typePills = append(typePills, s.PillInactive.Render(string(tp)))
			}
		}
		lines = append(lines, labelStyle(m.modal.fieldIdx == 1).Render("Side (←/→)")+"   "+strings.Join(sidePills, " "))
		lines = append(lines, labelStyle(m.modal.fieldIdx == 2).Render("Type (←/→)")+"   "+strings.Join(typePills, " "), "")
		lines = append(lines, labelStyle(m.modal.fieldIdx == 3).Render("Symbol"), m.modal.inputs[0].View())
		lines = append(lines, labelStyle(m.modal.fieldIdx == 4).Render("Quantity"), m.modal.inputs[1].View())
		if paperOrderTypes[m.modal.orderTypeIdx] == domain.OrderLimit {
			lines = append(lines, labelStyle(m.modal.fieldIdx == 5).Render("Limit Price ($)"), m.modal.inputs[2].View())
		}
		lines = append(lines, labelStyle(m.modal.fieldIdx == 6).Render("Strategy Attribution Tag"), m.modal.inputs[3].View())
		if m.modal.errMsg != "" {
			lines = append(lines, "", s.ErrorText.Render("⚠ "+m.modal.errMsg))
		}
		lines = append(lines, "", s.Muted.Render("Tab/↑↓: Next Field  •  Enter: Route Paper Ticket  •  Esc: Cancel"))

	case modalDividend:
		lines = append(lines, s.ModalTitle.Render("Credit Cash Dividend Across Open Positions"), "")
		lines = append(lines, labelStyle(m.modal.fieldIdx == 0).Render("Ticker Symbol"), m.modal.inputs[0].View(), "")
		lines = append(lines, labelStyle(m.modal.fieldIdx == 1).Render("Cash Dividend per Share"), m.modal.inputs[1].View())
		if m.modal.errMsg != "" {
			lines = append(lines, "", s.ErrorText.Render("⚠ "+m.modal.errMsg))
		}
		lines = append(lines, "", s.Muted.Render("Tab: Switch  •  Enter: Post to Broker Cash & Ledger  •  Esc: Cancel"))

	case modalPriceAlert:
		lines = append(lines, s.ModalTitle.Render("Price Alert — "+m.modal.alertSymbol), "")
		condPills := []string{}
		if m.modal.alertAbove {
			condPills = append(condPills, s.PillActive.Render("ABOVE ▲"), s.PillInactive.Render("BELOW ▼"))
		} else {
			condPills = append(condPills, s.PillInactive.Render("ABOVE ▲"), s.PillActive.Render("BELOW ▼"))
		}
		last := "no live quote"
		if m.ws.SecurityDetail != nil && m.ws.SecurityDetail.Symbol == m.modal.alertSymbol && m.ws.SecurityDetail.Price > 0 {
			last = domain.FormatMoney(decimal.NewFromFloat(m.ws.SecurityDetail.Price), m.ws.SecurityDetail.Currency, m.privacy)
		}
		lines = append(lines, labelStyle(m.modal.fieldIdx == 0).Render("Condition (←/→)")+"   "+strings.Join(condPills, " "), "")
		lines = append(lines, labelStyle(m.modal.fieldIdx == 1).Render("Target Price ("+m.ws.BaseCurrency+")"), m.modal.inputs[0].View())
		lines = append(lines, labelStyle(m.modal.fieldIdx == 2).Render("Note"), m.modal.inputs[1].View(), "")
		lines = append(lines, s.Muted.Render("Last "+last+"  ·  Fires once when the level is reached; re-arm from the web Alert ticket."))
		if m.modal.errMsg != "" {
			lines = append(lines, "", s.ErrorText.Render("⚠ "+m.modal.errMsg))
		}
		lines = append(lines, "", s.Muted.Render("Tab/↑↓: Next Field  •  ←/→: Above/Below  •  Enter: Arm Alert  •  Esc: Cancel"))

	case modalComposeMail:
		lines = append(lines, s.ModalTitle.Render("Compose Desk Mail / Research Memo (<MSG>)"), "")
		lines = append(lines, labelStyle(m.modal.fieldIdx == 0).Render("To Desk"), m.modal.inputs[0].View())
		lines = append(lines, labelStyle(m.modal.fieldIdx == 1).Render("Subject"), m.modal.inputs[1].View())
		lines = append(lines, labelStyle(m.modal.fieldIdx == 2).Render("Memo Body"), m.modal.inputs[2].View())
		if m.modal.errMsg != "" {
			lines = append(lines, "", s.ErrorText.Render("⚠ "+m.modal.errMsg))
		}
		lines = append(lines, "", s.Muted.Render("Tab/↑↓: Next Field  •  Enter: Dispatch to SENT  •  Esc: Cancel"))

	case modalHelp:
		lines = append(lines,
			s.ModalTitle.Render("Myrida Renaissance & Bloomberg Workstation — Shortcuts"),
			"",
			s.SectionHeader.Render("9 Workspaces, Vim Navigation & Bloomberg <GO> Omnibox"),
			"  1..9 / F1..F9      1 OVW · 2 PORT · 3 SCR · 4 LAB · 5 DES · 6 TOP · 7 MSG · 8 RSK · 9 OMS",
			"  / or : or Ctrl+K   Bloomberg <GO> Omnibox (NVDA, TSLA, TOP, MSG, RSK, OMS, DEMO, EXPORT)",
			"  j/k · g/G · ^D/^U  Smooth row cursor, jump Top/Bottom (g/G), half-page scroll, Mouse Wheel",
			"",
			s.SectionHeader.Render("Renaissance Quant Lab (4) & Risk Cockpit (8)"),
			"  v                  Cycle 4 Lab Sessions: Tearsheet+PSR → Monthly+MC → 5×5 Sweep → Cross-Section",
			"  , / .  •  [ / ]    Cycle active Quant Strategy  •  Cycle 1Y / 2Y / 5Y backtest horizon",
			"  n / e / E          Write New DSL Strategy (n)  •  Edit DSL (e)  •  Export CSV+JSON (E)",
			"",
			s.SectionHeader.Render("News <TOP> (6), Desk Mail <MSG> (7) & Paper Blotter <OMS> (9)"),
			"  h / l              Switch Wire Desks (TOP/MY BOOK/TECH/MACRO) or Mail Folders (TOP..SENT)",
			"  o / F / x / V      Stage Paper Order (o)  •  Fill Open (F)  •  Cancel (x)  •  Dividend (V)",
			"",
			s.SectionHeader.Render("Quote <DES> (5) & Server-Side Price Alerts"),
			"  !                  Arm an ABOVE/BELOW price alert for the active security",
			"  [!] strip          Armed and triggered levels render under Portfolio Exposure; triggers raise a status line",
		)
	}

	return s.ModalBox.Width(modalW).Render(strings.Join(lines, "\n"))
}

func (m *AppModel) updatePaperOrderModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	isLimit := paperOrderTypes[m.modal.orderTypeIdx] == domain.OrderLimit
	focusInput := func() {
		for i := range m.modal.inputs {
			m.modal.inputs[i].Blur()
		}
		if idx := m.modal.fieldIdx - 3; idx >= 0 && idx < len(m.modal.inputs) {
			m.modal.inputs[idx].Focus()
		}
	}

	stepField := func(delta int) {
		for i := 0; i < 8; i++ {
			m.modal.fieldIdx = (m.modal.fieldIdx + delta + 7) % 7
			if !isLimit && m.modal.fieldIdx == 5 {
				continue
			}
			break
		}
		focusInput()
	}

	switch key {
	case "tab", "down":
		stepField(1)
		return m, nil
	case "shift+tab", "up":
		stepField(-1)
		return m, nil
	case "left":
		switch m.modal.fieldIdx {
		case 0:
			m.modal.brokerIdx = (m.modal.brokerIdx - 1 + len(m.modal.brokers)) % len(m.modal.brokers)
			return m, nil
		case 1:
			m.modal.orderSideIdx = (m.modal.orderSideIdx - 1 + len(paperOrderSides)) % len(paperOrderSides)
			return m, nil
		case 2:
			m.modal.orderTypeIdx = (m.modal.orderTypeIdx - 1 + len(paperOrderTypes)) % len(paperOrderTypes)
			return m, nil
		}
	case "right", " ":
		switch m.modal.fieldIdx {
		case 0:
			m.modal.brokerIdx = (m.modal.brokerIdx + 1) % len(m.modal.brokers)
			return m, nil
		case 1:
			m.modal.orderSideIdx = (m.modal.orderSideIdx + 1) % len(paperOrderSides)
			return m, nil
		case 2:
			m.modal.orderTypeIdx = (m.modal.orderTypeIdx + 1) % len(paperOrderTypes)
			return m, nil
		}
	case "enter":
		sym := strings.ToUpper(strings.TrimSpace(m.modal.inputs[0].Value()))
		qtyRaw := strings.ReplaceAll(strings.TrimSpace(m.modal.inputs[1].Value()), ",", "")
		limRaw := strings.ReplaceAll(strings.TrimSpace(m.modal.inputs[2].Value()), ",", "")
		strat := strings.TrimSpace(m.modal.inputs[3].Value())

		if sym == "" {
			m.modal.errMsg = "Symbol is required"
			return m, nil
		}
		qty, err := decimal.NewFromString(qtyRaw)
		if err != nil || !qty.IsPositive() {
			m.modal.errMsg = "Quantity must be greater than zero"
			return m, nil
		}
		var limPtr *decimal.Decimal
		if isLimit {
			lp, err := decimal.NewFromString(limRaw)
			if err != nil || !lp.IsPositive() {
				m.modal.errMsg = "Limit price must be > 0 for LIMIT orders"
				return m, nil
			}
			limPtr = &lp
		}

		req := api.CreatePaperOrderRequest{
			AccountID:  m.modal.brokers[m.modal.brokerIdx].ID,
			Symbol:     sym,
			Side:       paperOrderSides[m.modal.orderSideIdx],
			OrderType:  paperOrderTypes[m.modal.orderTypeIdx],
			Quantity:   qty,
			LimitPrice: limPtr,
			Strategy:   strat,
		}
		m.modal = modalState{kind: modalNone}
		m.activeTab = tabBlotter
		return m, m.submitPaperOrderCmd(req)
	}

	if idx := m.modal.fieldIdx - 3; idx >= 0 && idx < len(m.modal.inputs) {
		var cmd tea.Cmd
		m.modal.inputs[idx], cmd = m.modal.inputs[idx].Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *AppModel) updateDividendModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "tab", "down", "shift+tab", "up":
		m.modal.fieldIdx = 1 - m.modal.fieldIdx
		for i := range m.modal.inputs {
			if i == m.modal.fieldIdx {
				m.modal.inputs[i].Focus()
			} else {
				m.modal.inputs[i].Blur()
			}
		}
		return m, nil
	case "enter":
		sym := strings.ToUpper(strings.TrimSpace(m.modal.inputs[0].Value()))
		amt, err := decimal.NewFromString(strings.TrimSpace(m.modal.inputs[1].Value()))
		if sym == "" || err != nil || !amt.IsPositive() {
			m.modal.errMsg = "Enter a valid ticker and positive dividend per share"
			return m, nil
		}
		m.modal = modalState{kind: modalNone}
		return m, m.postDividendCmd(api.PostPaperDividendRequest{Symbol: sym, PerShare: amt})
	}
	var cmd tea.Cmd
	m.modal.inputs[m.modal.fieldIdx], cmd = m.modal.inputs[m.modal.fieldIdx].Update(msg)
	return m, cmd
}

func (m *AppModel) updatePriceAlertModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	focusField := func() {
		for i := range m.modal.inputs {
			if m.modal.fieldIdx == i+1 {
				m.modal.inputs[i].Focus()
			} else {
				m.modal.inputs[i].Blur()
			}
		}
	}

	switch key {
	case "tab", "down":
		m.modal.fieldIdx = (m.modal.fieldIdx + 1) % 3
		focusField()
		return m, nil
	case "shift+tab", "up":
		m.modal.fieldIdx = (m.modal.fieldIdx + 2) % 3
		focusField()
		return m, nil
	case "left", "right", " ":
		if m.modal.fieldIdx == 0 {
			m.modal.alertAbove = !m.modal.alertAbove
			if sec := m.ws.SecurityDetail; sec != nil && sec.Price > 0 && strings.EqualFold(sec.Symbol, m.modal.alertSymbol) {
				factor := 0.98
				if m.modal.alertAbove {
					factor = 1.02
				}
				suggested := decimal.NewFromFloat(sec.Price * factor).Round(2).StringFixed(2)
				m.modal.inputs[0].SetValue(suggested)
				m.modal.inputs[0].CursorEnd()
			}
			return m, nil
		}
	case "enter":
		target, err := decimal.NewFromString(strings.ReplaceAll(strings.TrimSpace(m.modal.inputs[0].Value()), ",", ""))
		if err != nil || !target.IsPositive() {
			m.modal.errMsg = "Target price must be greater than zero"
			return m, nil
		}
		condition := domain.AlertBelow
		label := "below"
		if m.modal.alertAbove {
			condition = domain.AlertAbove
			label = "above"
		}
		note := strings.TrimSpace(m.modal.inputs[1].Value())
		sym := m.modal.alertSymbol
		m.modal = modalState{kind: modalNone}
		return m, m.mutateAndReloadCmd(
			fmt.Sprintf("Price alert armed: %s %s %s (checked on every market sync)", sym, label, domain.FormatMoney(target, m.ws.BaseCurrency, m.privacy)),
			func(ctx context.Context) error {
				_, err := m.client.CreatePriceAlert(ctx, api.CreatePriceAlertRequest{
					Symbol:    sym,
					Condition: condition,
					Target:    target,
					Note:      note,
				})
				return err
			},
		)
	}

	if m.modal.fieldIdx == 0 {
		return m, nil
	}
	idx := m.modal.fieldIdx - 1
	var cmd tea.Cmd
	m.modal.inputs[idx], cmd = m.modal.inputs[idx].Update(msg)
	return m, cmd
}

func (m *AppModel) updateComposeMailModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "tab", "down":
		m.modal.fieldIdx = (m.modal.fieldIdx + 1) % 3
		for i := range m.modal.inputs {
			if i == m.modal.fieldIdx {
				m.modal.inputs[i].Focus()
			} else {
				m.modal.inputs[i].Blur()
			}
		}
		return m, nil
	case "shift+tab", "up":
		m.modal.fieldIdx = (m.modal.fieldIdx + 2) % 3
		for i := range m.modal.inputs {
			if i == m.modal.fieldIdx {
				m.modal.inputs[i].Focus()
			} else {
				m.modal.inputs[i].Blur()
			}
		}
		return m, nil
	case "enter":
		to := strings.TrimSpace(m.modal.inputs[0].Value())
		subj := strings.TrimSpace(m.modal.inputs[1].Value())
		body := strings.TrimSpace(m.modal.inputs[2].Value())
		if subj == "" {
			m.modal.errMsg = "Subject is required"
			return m, nil
		}
		if to == "" {
			to = "Desk Journal"
		}
		if body == "" {
			body = subj
		}
		id := fmt.Sprintf("sent-%d", time.Now().UnixNano())
		m.sentMails = append([]deskMailItem{{
			ID:        id,
			Folder:    "SENT",
			From:      "You → " + to,
			Role:      "Desk Dispatch",
			Subject:   subj,
			Preview:   truncateWidth(body, 60),
			Priority:  "NORMAL",
			Timestamp: time.Now(),
			Body:      []string{body},
			Tags:      []string{"MEMO", "SENT"},
		}}, m.sentMails...)
		m.mailRead[id] = true
		m.mailFolderIdx = 4 // SENT folder
		m.mailCursor = 0
		m.modal = modalState{kind: modalNone}
		m.setStatus("Dispatched memo to SENT folder")
		return m, nil
	}
	var cmd tea.Cmd
	m.modal.inputs[m.modal.fieldIdx], cmd = m.modal.inputs[m.modal.fieldIdx].Update(msg)
	return m, cmd
}
