package tui

import (
	"fmt"
	"strings"

	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/JasonHonKL/Myrida/internal/quant"
	"github.com/charmbracelet/lipgloss"
	"github.com/shopspring/decimal"
)

func (m *AppModel) renderDiscoverTab(bodyW, bodyH int) string {
	filterCard := m.renderDiscoverHeaderCard(bodyW)
	hdrH := lipgloss.Height(filterCard)
	remH := maxInt(8, bodyH-hdrH)

	if bodyW >= 96 {
		leftW := bodyW * 64 / 100
		rightW := bodyW - leftW
		return lipgloss.JoinVertical(
			lipgloss.Left,
			filterCard,
			lipgloss.JoinHorizontal(
				lipgloss.Top,
				m.renderScreenerTablePane(leftW, remH),
				m.renderScreenerInspectorPane(rightW, remH),
			),
		)
	}
	tableH := maxInt(7, remH*60/100)
	inspH := maxInt(6, remH-tableH)
	return lipgloss.JoinVertical(
		lipgloss.Left,
		filterCard,
		m.renderScreenerTablePane(bodyW, tableH),
		m.renderScreenerInspectorPane(bodyW, inspH),
	)
}

func (m *AppModel) renderDiscoverHeaderCard(outerW int) string {
	s := m.styles
	innerW := maxInt(20, outerW-4)

	var catPills []string
	for i, cat := range domain.UniverseCategories {
		if i == m.discoverCatIdx {
			catPills = append(catPills, s.PillActive.Render(cat))
		} else {
			catPills = append(catPills, s.PillInactive.Render(cat))
		}
	}
	row1Left := lipgloss.JoinHorizontal(lipgloss.Center, catPills...)
	row1Right := s.Muted.Render("[h/l] Category   [f] Search Yahoo")
	gap1 := maxInt(1, innerW-lipgloss.Width(row1Left)-lipgloss.Width(row1Right))
	row1 := row1Left
	if lipgloss.Width(row1Left)+lipgloss.Width(row1Right)+1 <= innerW {
		row1 = row1Left + strings.Repeat(" ", gap1) + row1Right
	}

	stratName := "Default"
	if st, ok := m.activeStrategy(); ok {
		stratName = st.Name
	}
	sortName := string(quant.AllSortFields[m.discoverSortIdx])
	scanStatus := ""
	if m.ws.Refreshing {
		scanStatus = s.BadgeWarn.Render("↻ Syncing OHLCV...")
	}

	row2Left := fmt.Sprintf("%s %s    %s %s %s",
		s.Muted.Render("Active Strategy [,/·]:"),
		s.Accent.Render("◂ "+stratName+" ▸"),
		s.Muted.Render("Sort [o]:"),
		s.AccentAlt.Render(sortName),
		scanStatus,
	)
	row2Right := s.Muted.Render("[Enter/i] <DES> Quote  •  [b] Backtest  •  [s] Buy  •  [w] ★")
	gap2 := maxInt(1, innerW-lipgloss.Width(row2Left)-lipgloss.Width(row2Right))
	row2 := row2Left
	if lipgloss.Width(row2Left)+lipgloss.Width(row2Right)+1 <= innerW {
		row2 = row2Left + strings.Repeat(" ", gap2) + row2Right
	}

	return s.PaneBlurred.Width(outerW - 2).Render(row1 + "\n" + row2)
}

func (m *AppModel) renderScreenerTablePane(outerW, outerH int) string {
	s := m.styles
	innerW := maxInt(20, outerW-4)
	innerH := maxInt(5, outerH-2)
	rows := m.ws.ScreenerRows

	title := s.PaneTitleFocus.Render(fmt.Sprintf("Quant Stock Recommendations (%d)", len(rows)))
	sub := s.Muted.Render("Multi-factor technicals + live DSL signals")
	gap := maxInt(1, innerW-lipgloss.Width(title)-lipgloss.Width(sub))
	topLine := title
	if lipgloss.Width(title)+lipgloss.Width(sub)+1 <= innerW {
		topLine = title + strings.Repeat(" ", gap) + sub
	}

	showSharpe := innerW >= 78
	showTrend := innerW >= 68
	hdrParts := []string{
		padRight("   SYM", 9),
		padLeft("PRICE", 9),
		padLeft("1D%", 8),
		padLeft("1M%", 8),
		padLeft("RSI", 6),
	}
	if showTrend {
		hdrParts = append(hdrParts, padRight("TREND", 10))
	}
	if showSharpe {
		hdrParts = append(hdrParts, padLeft("SHARPE", 7))
	}
	hdrParts = append(hdrParts,
		padRight("SIGNAL", 13),
		padRight("SCORE / VERDICT", 16),
	)
	colHdr := s.TableHeader.Width(innerW).Render(strings.Join(hdrParts, " "))

	bodyRows := maxInt(1, innerH-3)
	if len(rows) == 0 {
		empty := lipgloss.Place(innerW, bodyRows, lipgloss.Center, lipgloss.Center,
			s.Muted.Render("No tickers in this filter — press [w] on any ticker to star it, or [f] to search Yahoo Finance."))
		return s.PaneFocused.Width(outerW - 2).Height(innerH).Render(lipgloss.JoinVertical(lipgloss.Left, topLine, colHdr, empty))
	}

	if m.discoverCursor < m.discoverScroll {
		m.discoverScroll = m.discoverCursor
	} else if m.discoverCursor >= m.discoverScroll+bodyRows {
		m.discoverScroll = m.discoverCursor - bodyRows + 1
	}
	m.discoverScroll = clampInt(m.discoverScroll, 0, maxInt(0, len(rows)-bodyRows))

	var lines []string
	end := minInt(len(rows), m.discoverScroll+bodyRows)
	for i := m.discoverScroll; i < end; i++ {
		r := rows[i]
		sel := i == m.discoverCursor
		lines = append(lines, m.formatScreenerRow(r, sel, showTrend, showSharpe, innerW))
	}
	for len(lines) < bodyRows {
		lines = append(lines, "")
	}

	content := lipgloss.JoinVertical(lipgloss.Left, topLine, colHdr, strings.Join(lines[:bodyRows], "\n"))
	return s.PaneFocused.Width(outerW - 2).Height(innerH).Render(content)
}

func (m *AppModel) formatScreenerRow(r quant.ScreenerRow, selected, showTrend, showSharpe bool, width int) string {
	s := m.styles
	prefix := "  "
	if selected {
		prefix = "▸ "
	}
	star := " "
	if r.Watchlisted {
		star = "★"
	}
	symCol := padRight(prefix+star+truncateWidth(r.Symbol, 6), 9)

	pxStr := "—"
	dayStr := "—"
	momStr := "—"
	rsiStr := "—"
	sharpeStr := "—"
	if r.Price > 0 {
		pxStr = fmt.Sprintf("$%.2f", r.Price)
		dayStr = fmt.Sprintf("%+.2f%%", r.DayChangePct)
	}
	if r.QuantScore > 0 {
		momStr = fmt.Sprintf("%+.1f%%", r.Return1MPct)
		if r.HasRSI {
			rsiStr = fmt.Sprintf("%.0f", r.RSI14)
		}
		sharpeStr = fmt.Sprintf("%.2f", r.Sharpe1Y)
	}

	dayCell := padLeft(dayStr, 8)
	momCell := padLeft(momStr, 8)
	if !selected && r.Price > 0 {
		dayCell = s.SignedStyle(r.DayChangePct > 0, r.DayChangePct < 0).Render(dayCell)
		momCell = s.SignedStyle(r.Return1MPct > 0, r.Return1MPct < 0).Render(momCell)
	}

	parts := []string{
		symCol,
		padLeft(pxStr, 9),
		dayCell,
		momCell,
		padLeft(rsiStr, 6),
	}
	if showTrend {
		trCell := padRight(truncateWidth(r.TrendLabel, 10), 10)
		if !selected {
			if strings.Contains(r.TrendLabel, "↑") || strings.Contains(r.TrendLabel, "↗") {
				trCell = s.Positive.Render(trCell)
			} else if strings.Contains(r.TrendLabel, "↓") {
				trCell = s.Negative.Render(trCell)
			}
		}
		parts = append(parts, trCell)
	}
	if showSharpe {
		parts = append(parts, padLeft(sharpeStr, 7))
	}

	sigCell := padRight(truncateWidth(r.StrategySignal, 13), 13)
	if !selected {
		switch r.SignalRank {
		case 3:
			sigCell = s.Positive.Bold(true).Render(sigCell)
		case 2:
			sigCell = s.Positive.Render(sigCell)
		case 0:
			sigCell = s.Negative.Render(sigCell)
		default:
			sigCell = s.Muted.Render(sigCell)
		}
	}

	verdictRaw := "syncing..."
	if r.QuantScore > 0 {
		verdictRaw = fmt.Sprintf("%2d · %s", r.QuantScore, r.Verdict)
	}
	verdictCell := padRight(truncateWidth(verdictRaw, 16), 16)
	if !selected && r.QuantScore > 0 {
		switch {
		case r.QuantScore >= 80:
			verdictCell = s.Positive.Bold(true).Render(verdictCell)
		case r.QuantScore >= 67:
			verdictCell = s.Accent.Render(verdictCell)
		case r.QuantScore < 52:
			verdictCell = s.Negative.Render(verdictCell)
		}
	}

	parts = append(parts, sigCell, verdictCell)
	joined := strings.Join(parts, " ")
	if selected {
		return s.RowCursor.Width(width).Render(joined)
	}
	return joined
}

func (m *AppModel) renderScreenerInspectorPane(outerW, outerH int) string {
	s := m.styles
	innerW := maxInt(18, outerW-4)
	innerH := maxInt(5, outerH-2)
	rows := m.ws.ScreenerRows

	if len(rows) == 0 || m.discoverCursor >= len(rows) {
		return s.PaneBlurred.Width(outerW - 2).Height(innerH).Render(s.Muted.Render("Select a stock to inspect quant signals."))
	}
	r := rows[m.discoverCursor]

	starBadge := ""
	if r.Watchlisted {
		starBadge = s.Warning.Render(" ★ Watchlisted")
	}

	var verdictBadge string
	switch {
	case r.QuantScore >= 80:
		verdictBadge = s.ChipBuy.Render(fmt.Sprintf(" %s · %d/99 ", r.Verdict, r.QuantScore))
	case r.QuantScore >= 67:
		verdictBadge = s.PillActive.Render(fmt.Sprintf(" %s · %d/99 ", r.Verdict, r.QuantScore))
	case r.QuantScore > 0 && r.QuantScore < 52:
		verdictBadge = s.ChipExit.Render(fmt.Sprintf("%s · %d/99", r.Verdict, r.QuantScore))
	default:
		verdictBadge = s.Muted.Render(fmt.Sprintf("%s · %d/99", r.Verdict, r.QuantScore))
	}

	pxText := "Syncing..."
	if r.Price > 0 {
		pxText = domain.FormatMoney(decimal.NewFromFloat(r.Price), "USD", false)
	}
	dayStyle := s.SignedStyle(r.DayChangePct > 0, r.DayChangePct < 0)

	lines := []string{
		s.PaneTitleBlur.Render("Quant Signal Inspector"),
		"",
		s.Bold.Render(r.Symbol) + "  " + s.Secondary.Render(truncateWidth(r.Name, maxInt(10, innerW-10))) + starBadge,
		fmt.Sprintf("%s   %s   %s", s.CardValue.Render(pxText), dayStyle.Render(fmt.Sprintf("%+.2f%% 1D", r.DayChangePct)), verdictBadge),
	}

	if r.Sparkline != "" {
		sparkStyle := s.SignedStyle(r.Return1MPct >= 0, r.Return1MPct < 0)
		lines = append(lines,
			"",
			s.Muted.Render("22-Day Trajectory: ")+sparkStyle.Render(r.Sparkline),
		)
	}

	rsiTxt := "—"
	if r.HasRSI {
		rsiTxt = fmt.Sprintf("%.1f", r.RSI14)
	}
	smaTxt := "—"
	if r.HasSMA20 && r.SMA20 > 0 {
		if r.HasSMA50 && r.SMA50 > 0 {
			smaTxt = fmt.Sprintf("$%.1f / $%.1f", r.SMA20, r.SMA50)
		} else {
			smaTxt = fmt.Sprintf("$%.1f", r.SMA20)
		}
	}

	lines = append(lines,
		"",
		s.SectionHeader.Render("Factor & Risk Profile"),
		fmt.Sprintf("  1M / 3M Mom:   %+.1f%%  /  %+.1f%%", r.Return1MPct, r.Return3MPct),
		fmt.Sprintf("  RSI(14):       %s   (%s)", rsiTxt, r.TrendLabel),
		fmt.Sprintf("  SMA 20 / 50:   %s", smaTxt),
		fmt.Sprintf("  1Y Sharpe:     %.2f   (Vol %.1f%%)", r.Sharpe1Y, r.AnnualVolPct),
		fmt.Sprintf("  1Y Max DD:     %.1f%%", r.MaxDrawdownPct),
		"",
		s.SectionHeader.Render("Active Strategy Fit"),
		fmt.Sprintf("  Live Signal:   %s", s.Bold.Render(r.StrategySignal)),
		fmt.Sprintf("  1Y Strat Ret:  %+.1f%% (Sharpe %.2f)", r.StratRetPct, r.StratSharpe),
		"",
		s.SectionHeader.Render("Why This Verdict"),
	)

	for _, reason := range r.Reasons {
		lines = append(lines, s.Secondary.Render("  • "+truncateWidth(reason, maxInt(12, innerW-4))))
	}

	lines = append(lines,
		"",
		s.KeyHint.Render("[Enter/i]")+" <DES> Terminal  "+s.KeyHint.Render("[b]")+" Backtest",
		s.KeyHint.Render("[s]")+" Add to Portfolio      "+s.KeyHint.Render("[w]")+" Watchlist ★",
	)

	for len(lines) < innerH {
		lines = append(lines, "")
	}
	return s.PaneBlurred.Width(outerW - 2).Height(innerH).Render(strings.Join(lines[:innerH], "\n"))
}
