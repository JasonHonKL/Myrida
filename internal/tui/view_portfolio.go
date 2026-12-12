package tui

import (
	"fmt"
	"strings"

	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/charmbracelet/lipgloss"
	"github.com/shopspring/decimal"
)

const (
	portFocusAccounts = 0
	portFocusHoldings = 1
)

func (m *AppModel) renderPortfolioTab(bodyW, bodyH int) string {
	if bodyW >= 92 {
		leftW := clampInt(bodyW*30/100, 30, 42)
		rightW := bodyW - leftW
		return lipgloss.JoinHorizontal(
			lipgloss.Top,
			m.renderAccountsPane(leftW, bodyH, m.portfolioFocus == portFocusAccounts),
			m.renderHoldingsPane(rightW, bodyH, m.portfolioFocus == portFocusHoldings),
		)
	}
	acctH := maxInt(7, bodyH*34/100)
	holdH := maxInt(7, bodyH-acctH)
	return lipgloss.JoinVertical(
		lipgloss.Left,
		m.renderAccountsPane(bodyW, acctH, m.portfolioFocus == portFocusAccounts),
		m.renderHoldingsPane(bodyW, holdH, m.portfolioFocus == portFocusHoldings),
	)
}

func (m *AppModel) renderAccountsPane(outerW, outerH int, focused bool) string {
	s := m.styles
	boxStyle := s.PaneBlurred
	titleStyle := s.PaneTitleBlur
	if focused {
		boxStyle = s.PaneFocused
		titleStyle = s.PaneTitleFocus
	}

	innerW := maxInt(16, outerW-4)
	innerH := maxInt(4, outerH-2)
	ccy := m.ws.BaseCurrency

	title := titleStyle.Render("Accounts")
	hint := s.Muted.Render("[a] +New  [u] Cash$")
	hdrGap := maxInt(1, innerW-lipgloss.Width(title)-lipgloss.Width(hint))
	headerLine := title + strings.Repeat(" ", hdrGap) + hint

	type renderedLine struct {
		text    string
		itemIdx int
	}
	var lines []renderedLine

	allVal := domain.FormatCompactMoney(m.ws.GlobalSummary.TotalNetWorth, ccy, m.privacy)
	lines = append(lines, renderedLine{
		text:    m.formatAccountLine(0, "All Accounts", "", allVal, innerW, focused),
		itemIdx: 0,
	})

	bankTotal := decimal.Zero
	brokerTotal := decimal.Zero
	hasBanks := false
	hasBrokers := false
	for _, it := range m.accountItems[1:] {
		if it.val.Account.Type == domain.AccountBank {
			hasBanks = true
			bankTotal = bankTotal.Add(it.val.TotalBase)
		} else {
			hasBrokers = true
			brokerTotal = brokerTotal.Add(it.val.TotalBase)
		}
	}

	if hasBanks {
		lines = append(lines, renderedLine{text: "", itemIdx: -1})
		sec := fmt.Sprintf("── BANKS · %s", domain.FormatCompactMoney(bankTotal, ccy, m.privacy))
		lines = append(lines, renderedLine{text: s.SectionHeader.Render(truncateWidth(sec, innerW)), itemIdx: -1})
		for idx, it := range m.accountItems {
			if idx == 0 || it.val.Account.Type != domain.AccountBank {
				continue
			}
			ccyTag := ""
			if !strings.EqualFold(it.val.Account.Currency, ccy) {
				ccyTag = it.val.Account.Currency
			}
			amt := domain.FormatCompactMoney(it.val.TotalBase, ccy, m.privacy)
			lines = append(lines, renderedLine{
				text:    m.formatAccountLine(idx, it.val.Account.Name, ccyTag, amt, innerW, focused),
				itemIdx: idx,
			})
		}
	}

	if hasBrokers {
		lines = append(lines, renderedLine{text: "", itemIdx: -1})
		sec := fmt.Sprintf("── BROKERS · %s", domain.FormatCompactMoney(brokerTotal, ccy, m.privacy))
		lines = append(lines, renderedLine{text: s.SectionHeader.Render(truncateWidth(sec, innerW)), itemIdx: -1})
		for idx, it := range m.accountItems {
			if idx == 0 || it.val.Account.Type != domain.AccountBroker {
				continue
			}
			ccyTag := ""
			if !strings.EqualFold(it.val.Account.Currency, ccy) {
				ccyTag = it.val.Account.Currency
			}
			amt := domain.FormatCompactMoney(it.val.TotalBase, ccy, m.privacy)
			lines = append(lines, renderedLine{
				text:    m.formatAccountLine(idx, it.val.Account.Name, ccyTag, amt, innerW, focused),
				itemIdx: idx,
			})
			cashNote := fmt.Sprintf("   Cash: %s · %.1f%% NW",
				domain.FormatCompactMoney(it.val.CashBase, ccy, m.privacy),
				it.val.WeightPct.InexactFloat64(),
			)
			lines = append(lines, renderedLine{
				text:    s.Muted.Render(truncateWidth(cashNote, innerW)),
				itemIdx: -1,
			})
		}
	}

	if !hasBanks && !hasBrokers {
		lines = append(lines,
			renderedLine{text: "", itemIdx: -1},
			renderedLine{text: s.Secondary.Render(truncateWidth("No accounts yet.", innerW)), itemIdx: -1},
			renderedLine{text: s.Muted.Render(truncateWidth("Press [D] for Demo Portfolio", innerW)), itemIdx: -1},
			renderedLine{text: s.Muted.Render(truncateWidth("or [a] for 1-click presets:", innerW)), itemIdx: -1},
			renderedLine{text: s.Muted.Render(truncateWidth("IBKR · Fidelity · Schwab · Chase", innerW)), itemIdx: -1},
		)
	}

	availRows := maxInt(1, innerH-2)
	selectedLine := 0
	for i, l := range lines {
		if l.itemIdx == m.accountCursor {
			selectedLine = i
			break
		}
	}
	if selectedLine < m.accountScroll {
		m.accountScroll = selectedLine
	} else if selectedLine >= m.accountScroll+availRows {
		m.accountScroll = selectedLine - availRows + 1
	}
	m.accountScroll = clampInt(m.accountScroll, 0, maxInt(0, len(lines)-availRows))

	end := minInt(len(lines), m.accountScroll+availRows)
	visible := make([]string, 0, innerH)
	visible = append(visible, headerLine, "")
	for _, l := range lines[m.accountScroll:end] {
		visible = append(visible, l.text)
	}
	for len(visible) < innerH {
		visible = append(visible, "")
	}

	return boxStyle.Width(outerW - 2).Height(innerH).Render(strings.Join(visible[:innerH], "\n"))
}

func (m *AppModel) renderHoldingsPane(outerW, outerH int, focused bool) string {
	s := m.styles
	boxStyle := s.PaneBlurred
	titleStyle := s.PaneTitleBlur
	if focused {
		boxStyle = s.PaneFocused
		titleStyle = s.PaneTitleFocus
	}

	innerW := maxInt(20, outerW-4)
	innerH := maxInt(5, outerH-2)
	sum := m.ws.ScopedSummary
	ccy := m.ws.BaseCurrency

	scopedVal := domain.FormatMoney(sum.ScopedTotalBase, ccy, m.privacy)
	title := lipgloss.JoinHorizontal(
		lipgloss.Center,
		titleStyle.Render(fmt.Sprintf("Positions — %s ", sum.FilterName)),
		s.Bold.Render(scopedVal),
	)

	var plSummary string
	if sum.TotalUnrealPL != nil {
		plStr := domain.FormatSignedMoney(*sum.TotalUnrealPL, ccy, m.privacy)
		if sum.TotalUnrealPLPct != nil {
			plStr += " (" + domain.FormatPct(*sum.TotalUnrealPLPct, true) + ")"
		}
		plStyle := s.SignedStyle(sum.TotalUnrealPL.IsPositive(), sum.TotalUnrealPL.IsNegative())
		plSummary = s.Muted.Render("Unrealized: ") + plStyle.Render(plStr)
	} else {
		plSummary = s.Muted.Render("[s] +Stock   [i] <DES>   [b] Backtest   [e] Edit")
	}

	hdrGap := maxInt(1, innerW-lipgloss.Width(title)-lipgloss.Width(plSummary))
	var topLine string
	if lipgloss.Width(title)+lipgloss.Width(plSummary)+1 <= innerW {
		topLine = title + strings.Repeat(" ", hdrGap) + plSummary
	} else {
		topLine = title
	}

	cols := computeHoldingColumns(innerW, m.filterAccountID == 0)
	colHdr := s.TableHeader.Width(innerW).Render(formatHoldingTableHeader(cols, m.weightMode))
	bodyRows := maxInt(1, innerH-3)

	if len(sum.Holdings) == 0 && sum.ScopedCashBase.IsZero() {
		empty := lipgloss.Place(
			innerW, bodyRows, lipgloss.Center, lipgloss.Center,
			lipgloss.JoinVertical(
				lipgloss.Center,
				s.Secondary.Render("No stock positions in this view yet"),
				s.Muted.Render("Press [s] to add a stock with live autocomplete, [D] for Demo Tour, or [3] for Quant Recommendations."),
			),
		)
		content := lipgloss.JoinVertical(lipgloss.Left, topLine, colHdr, empty)
		return boxStyle.Width(outerW - 2).Height(innerH).Render(content)
	}

	reserveCashRow := 0
	if !sum.ScopedCashBase.IsZero() && bodyRows >= 2 {
		reserveCashRow = 1
	}
	stockSlots := maxInt(1, bodyRows-reserveCashRow)

	if m.holdingCursor < m.holdingScroll {
		m.holdingScroll = m.holdingCursor
	} else if m.holdingCursor >= m.holdingScroll+stockSlots {
		m.holdingScroll = m.holdingCursor - stockSlots + 1
	}
	m.holdingScroll = clampInt(m.holdingScroll, 0, maxInt(0, len(sum.Holdings)-stockSlots))

	var tableLines []string
	end := minInt(len(sum.Holdings), m.holdingScroll+stockSlots)
	for i := m.holdingScroll; i < end; i++ {
		row := sum.Holdings[i]
		selected := i == m.holdingCursor
		line := m.formatHoldingRow(row, cols, selected, focused, innerW)
		tableLines = append(tableLines, line)
	}

	if len(sum.Holdings) == 0 {
		tableLines = append(tableLines, s.Muted.Render("  (Cash-only account — press [s] to add stocks to a Broker account, or [u] to quick-edit cash)"))
	}

	if reserveCashRow == 1 {
		tableLines = append(tableLines, m.formatCashSummaryRow(cols, innerW))
	}

	for len(tableLines) < bodyRows {
		tableLines = append(tableLines, "")
	}

	content := lipgloss.JoinVertical(lipgloss.Left, topLine, colHdr, strings.Join(tableLines[:bodyRows], "\n"))
	return boxStyle.Width(outerW - 2).Height(innerH).Render(content)
}

type holdingCols struct {
	showAcct  bool
	showSpark bool
	showCost  bool
	showDay   bool
	symW      int
	acctW     int
	sparkW    int
	sharesW   int
	costW     int
	priceW    int
	valW      int
	pctW      int
	dayW      int
	plW       int
}

func computeHoldingColumns(innerW int, allAccounts bool) holdingCols {
	c := holdingCols{
		symW:    7,
		sharesW: 9,
		priceW:  10,
		valW:    12,
		pctW:    7,
		plW:     17,
	}
	used := 2 + c.symW + c.sharesW + c.priceW + c.valW + c.pctW + c.plW + 5
	if allAccounts && innerW >= used+12 {
		c.showAcct = true
		c.acctW = 11
		used += c.acctW + 1
	}
	if innerW >= used+11 {
		c.showCost = true
		c.costW = 10
		used += c.costW + 1
	}
	if innerW >= used+9 {
		c.showDay = true
		c.dayW = 8
		used += c.dayW + 1
	}
	if innerW >= used+11 {
		c.showSpark = true
		c.sparkW = 10
		used += c.sparkW + 1
	}
	if innerW > used {
		c.plW += minInt(7, innerW-used)
	}
	return c
}

func formatHoldingTableHeader(c holdingCols, weightMode string) string {
	pctHdr := "NW%"
	if weightMode == "invested" {
		pctHdr = "INV%"
	}
	parts := []string{padRight("  SYM", c.symW+2)}
	if c.showAcct {
		parts = append(parts, padRight("ACCOUNT", c.acctW))
	}
	if c.showSpark {
		parts = append(parts, padRight("TREND", c.sparkW))
	}
	parts = append(parts, padLeft("SHARES", c.sharesW))
	if c.showCost {
		parts = append(parts, padLeft("AVG COST", c.costW))
	}
	parts = append(parts,
		padLeft("PRICE", c.priceW),
		padLeft("VALUE", c.valW),
		padLeft(pctHdr, c.pctW),
	)
	if c.showDay {
		parts = append(parts, padLeft("1D%", c.dayW))
	}
	parts = append(parts, padLeft("UNREAL P&L", c.plW))
	return strings.Join(parts, " ")
}

func (m *AppModel) formatHoldingRow(r domain.HoldingRow, c holdingCols, selected, paneFocused bool, width int) string {
	prefix := "  "
	if selected {
		prefix = "▸ "
	}
	symLabel := r.Symbol
	if _, watched := m.ws.Watchlist[r.Symbol]; watched && len(symLabel) <= c.symW-2 {
		symLabel += "★"
	}
	parts := []string{padRight(prefix+truncateWidth(symLabel, c.symW), c.symW+2)}
	if c.showAcct {
		parts = append(parts, padRight(truncateWidth(r.AccountName, c.acctW), c.acctW))
	}
	if c.showSpark {
		spark := "—"
		if sp, ok := m.ws.HoldingSparklines[r.Symbol]; ok && sp != "" {
			spark = sp
		}
		sparkCell := padRight(truncateWidth(spark, c.sparkW), c.sparkW)
		if !selected && spark != "—" {
			sparkCell = m.styles.SignedStyle(r.DayChangePct.IsPositive(), r.DayChangePct.IsNegative()).Render(sparkCell)
		}
		parts = append(parts, sparkCell)
	}
	parts = append(parts, padLeft(truncateWidth(domain.FormatShares(r.Shares, m.privacy), c.sharesW), c.sharesW))
	if c.showCost {
		costStr := "—"
		if r.AvgCost != nil {
			costStr = domain.FormatMoney(*r.AvgCost, r.QuoteCurrency, m.privacy)
		} else if r.PartialCostInfo {
			costStr = "partial"
		}
		parts = append(parts, padLeft(truncateWidth(costStr, c.costW), c.costW))
	}

	priceStr := "—"
	if r.LatestPrice.IsPositive() {
		priceStr = domain.FormatMoney(r.LatestPrice, r.QuoteCurrency, m.privacy)
	}
	valStr := domain.FormatMoney(r.ValueBase, m.ws.BaseCurrency, m.privacy)

	wVal := r.WeightNetWorth
	if m.weightMode == "invested" {
		wVal = r.WeightInvested
	}
	pctStr := domain.FormatPct(wVal, false)

	parts = append(parts,
		padLeft(truncateWidth(priceStr, c.priceW), c.priceW),
		padLeft(truncateWidth(valStr, c.valW), c.valW),
		padLeft(truncateWidth(pctStr, c.pctW), c.pctW),
	)

	if c.showDay {
		dayStr := "—"
		if r.HasQuote {
			dayStr = domain.FormatPct(r.DayChangePct, true)
		}
		dayCell := padLeft(truncateWidth(dayStr, c.dayW), c.dayW)
		if !selected && r.HasQuote {
			dayCell = m.styles.SignedStyle(r.DayChangePct.IsPositive(), r.DayChangePct.IsNegative()).Render(dayCell)
		}
		parts = append(parts, dayCell)
	}

	plStr := "—"
	if r.UnrealizedPL != nil {
		plStr = domain.FormatSignedMoney(*r.UnrealizedPL, m.ws.BaseCurrency, m.privacy)
		if r.UnrealizedPLPct != nil {
			plStr += " " + domain.FormatPct(*r.UnrealizedPLPct, true) + ")"
			plStr = domain.FormatSignedMoney(*r.UnrealizedPL, m.ws.BaseCurrency, m.privacy) + " " + domain.FormatPct(*r.UnrealizedPLPct, true)
		}
	}
	plCell := padLeft(truncateWidth(plStr, c.plW), c.plW)
	if !selected && r.UnrealizedPL != nil {
		plCell = m.styles.SignedStyle(r.UnrealizedPL.IsPositive(), r.UnrealizedPL.IsNegative()).Render(plCell)
	}
	parts = append(parts, plCell)

	joined := strings.Join(parts, " ")
	if selected {
		if paneFocused {
			return m.styles.RowCursor.Width(width).Render(joined)
		}
		return m.styles.RowSelected.Width(width).Render(joined)
	}
	return joined
}

func (m *AppModel) formatCashSummaryRow(c holdingCols, width int) string {
	sum := m.ws.ScopedSummary
	parts := []string{padRight("  [CASH]", c.symW+2)}
	if c.showAcct {
		parts = append(parts, padRight(truncateWidth(sum.FilterName, c.acctW), c.acctW))
	}
	if c.showSpark {
		parts = append(parts, padRight("—", c.sparkW))
	}
	parts = append(parts, padLeft("—", c.sharesW))
	if c.showCost {
		parts = append(parts, padLeft("—", c.costW))
	}
	valStr := domain.FormatMoney(sum.ScopedCashBase, m.ws.BaseCurrency, m.privacy)
	pctStr := "—"
	if m.weightMode == "net_worth" {
		pctStr = domain.FormatPct(sum.CashPct, false)
	}
	parts = append(parts,
		padLeft("—", c.priceW),
		padLeft(truncateWidth(valStr, c.valW), c.valW),
		padLeft(truncateWidth(pctStr, c.pctW), c.pctW),
	)
	if c.showDay {
		parts = append(parts, padLeft("—", c.dayW))
	}
	parts = append(parts, padLeft("—", c.plW))
	return m.styles.Muted.Width(width).Render(strings.Join(parts, " "))
}
