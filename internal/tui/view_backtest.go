package tui

import (
	"fmt"
	"strings"

	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/charmbracelet/lipgloss"
	"github.com/shopspring/decimal"
)

func (m *AppModel) renderBacktestTab(bodyW, bodyH int) string {
	ctrlCard := m.renderBacktestControlBar(bodyW)
	ctrlH := lipgloss.Height(ctrlCard)
	remH := maxInt(10, bodyH-ctrlH)

	upperH := maxInt(10, remH*58/100)
	lowerH := maxInt(6, remH-upperH)

	if bodyW >= 96 {
		chartW := bodyW * 60 / 100
		tearW := bodyW - chartW

		dslW := bodyW * 42 / 100
		tradesW := bodyW - dslW

		upper := lipgloss.JoinHorizontal(
			lipgloss.Top,
			m.renderBacktestChartPane(chartW, upperH),
			m.renderBacktestTearsheetPane(tearW, upperH),
		)
		lower := lipgloss.JoinHorizontal(
			lipgloss.Top,
			m.renderBacktestDSLPane(dslW, lowerH),
			m.renderBacktestTradesPane(tradesW, lowerH),
		)
		return lipgloss.JoinVertical(lipgloss.Left, ctrlCard, upper, lower)
	}

	return lipgloss.JoinVertical(
		lipgloss.Left,
		ctrlCard,
		m.renderBacktestChartPane(bodyW, upperH),
		m.renderBacktestTearsheetPane(bodyW, lowerH),
	)
}

func (m *AppModel) renderBacktestControlBar(outerW int) string {
	s := m.styles
	innerW := maxInt(20, outerW-4)

	symBadge := s.PillActive.Render(" " + m.btSymbol + " ")
	var rangePills []string
	for _, r := range domain.BacktestRanges {
		if r == m.btRange {
			rangePills = append(rangePills, s.PillActive.Render(string(r)))
		} else {
			rangePills = append(rangePills, s.PillInactive.Render(string(r)))
		}
	}

	stratLabel := "No Strategy"
	if st, ok := m.activeStrategy(); ok {
		tag := "PRESET"
		if !st.IsBuiltin {
			tag = "CUSTOM"
		}
		stratLabel = fmt.Sprintf("◂ [%d/%d] %s (%s) ▸", m.strategyIdx+1, len(m.ws.Strategies), st.Name, tag)
	}

	left := fmt.Sprintf("%s %s   %s %s   %s %s",
		s.Muted.Render("Ticker [f]:"),
		symBadge,
		s.Muted.Render("Horizon [[/]]:"),
		lipgloss.JoinHorizontal(lipgloss.Center, rangePills...),
		s.Muted.Render("Strategy [,/·]:"),
		s.Accent.Render(stratLabel),
	)

	right := s.Muted.Render("[n] +Write DSL   [e] Edit   [i] <DES>   [E] Export")
	gap := maxInt(1, innerW-lipgloss.Width(left)-lipgloss.Width(right))
	line := left
	if lipgloss.Width(left)+lipgloss.Width(right)+1 <= innerW {
		line = left + strings.Repeat(" ", gap) + right
	}
	return s.PaneBlurred.Width(outerW - 2).Render(line)
}

func (m *AppModel) renderBacktestChartPane(outerW, outerH int) string {
	s := m.styles
	innerW := maxInt(20, outerW-4)
	innerH := maxInt(5, outerH-2)
	bt := m.ws.Backtest

	legend := lipgloss.JoinHorizontal(
		lipgloss.Center,
		s.PaneTitleFocus.Render(fmt.Sprintf("Equity Curve — %s (%s)   ", m.btSymbol, m.btRange)),
		s.ChartLineStrat.Bold(true).Render("━ Strategy"),
		"   ",
		s.ChartLineBench.Bold(true).Render("─ Buy & Hold"),
	)

	var rightInfo string
	if bt != nil && bt.BarCount > 0 {
		rightInfo = s.Muted.Render(fmt.Sprintf("%s → %s (%d bars)", bt.StartDate, bt.EndDate, bt.BarCount))
	}
	gap := maxInt(1, innerW-lipgloss.Width(legend)-lipgloss.Width(rightInfo))
	hdr := legend
	if rightInfo != "" && lipgloss.Width(legend)+lipgloss.Width(rightInfo)+1 <= innerW {
		hdr = legend + strings.Repeat(" ", gap) + rightInfo
	}

	var chartBody string
	if bt != nil && len(bt.Curve) > 0 {
		chartBody = renderBacktestEquityChart(innerW, maxInt(3, innerH-1), bt.Curve, m.chartStyle, m.ws.Refreshing, m.ws.BacktestErr, s)
	} else {
		chartBody = renderBacktestEquityChart(innerW, maxInt(3, innerH-1), nil, m.chartStyle, m.ws.Refreshing, m.ws.BacktestErr, s)
	}

	return s.PaneFocused.Width(outerW - 2).Height(innerH).Render(hdr + "\n" + chartBody)
}

func (m *AppModel) renderBacktestTearsheetPane(outerW, outerH int) string {
	s := m.styles
	innerH := maxInt(5, outerH-2)
	r := m.ws.Backtest

	if r == nil || r.BarCount == 0 {
		msg := "Syncing historical OHLCV bars from server..."
		if m.ws.BacktestErr != "" {
			msg = "⚠ " + m.ws.BacktestErr
		}
		return s.PaneBlurred.Width(outerW - 2).Height(innerH).Render(s.PaneTitleBlur.Render("Institutional Tearsheet") + "\n\n" + s.Muted.Render(msg))
	}

	retStyle := s.SignedStyle(r.TotalReturnPct > 0, r.TotalReturnPct < 0)
	alphaStyle := s.SignedStyle(r.AlphaPct > 0, r.AlphaPct < 0)
	oosStyle := s.SignedStyle(r.OutOfSampleSharpe >= 0.5, r.OutOfSampleSharpe < 0)

	var sigStyled string
	switch {
	case strings.Contains(r.CurrentSignal, "BUY"):
		sigStyled = s.ChipBuy.Render(" " + r.CurrentSignal + " ")
	case strings.Contains(r.CurrentSignal, "IN POSITION"):
		sigStyled = s.Positive.Bold(true).Render(r.CurrentSignal)
	case strings.Contains(r.CurrentSignal, "EXIT"):
		sigStyled = s.Negative.Bold(true).Render(r.CurrentSignal)
	default:
		sigStyled = s.Muted.Render(r.CurrentSignal)
	}

	finalEqStr := domain.FormatMoney(decimal.NewFromFloat(r.FinalEquity), "USD", false)
	benchEqStr := domain.FormatMoney(decimal.NewFromFloat(r.BenchmarkFinal), "USD", false)

	lines := []string{
		s.PaneTitleBlur.Render("Institutional Tearsheet"),
		fmt.Sprintf("Live Signal:   %s", sigStyled),
		"",
		fmt.Sprintf("Final Equity:  %s  (B&H %s)", s.Bold.Render(finalEqStr), s.Muted.Render(benchEqStr)),
		fmt.Sprintf("Total Return:  %s  (B&H %+.2f%%)", retStyle.Bold(true).Render(fmt.Sprintf("%+.2f%%", r.TotalReturnPct)), r.BenchmarkReturnPct),
		fmt.Sprintf("Net Alpha:     %s   CAGR: %+.2f%%", alphaStyle.Bold(true).Render(fmt.Sprintf("%+.2f%%", r.AlphaPct)), r.CAGRPct),
		"",
		fmt.Sprintf("Sharpe / Sort: %s  /  %.2f  (Calmar %.2f)", s.Bold.Render(fmt.Sprintf("%.2f", r.SharpeRatio)), r.SortinoRatio, r.CalmarRatio),
		fmt.Sprintf("Walk-Fwd OOS:  IS %.2f → OOS %s (%+.1f%%)", r.InSampleSharpe, oosStyle.Bold(true).Render(fmt.Sprintf("%.2f", r.OutOfSampleSharpe)), r.OutOfSampleRetPct),
		fmt.Sprintf("MaxDD / Ulcer: %s (%dd)  /  UI %.2f", s.Negative.Render(fmt.Sprintf("%.2f%%", r.MaxDrawdownPct)), r.MaxDDDurationDays, r.UlcerIndex),
		fmt.Sprintf("Ann Vol / Exp: %.1f%%  /  %.0f%% in mkt", r.AnnualVolPct, r.ExposurePct),
		"",
		fmt.Sprintf("Trades / Win%%: %d (%dW/%dL)  •  Win %.1f%%", r.TotalTrades, r.WinCount, r.LossCount, r.WinRatePct),
		fmt.Sprintf("PF / Payoff:   %.2f  •  W/L %.2fx  •  Exp %+.2f%%", r.ProfitFactor, r.PayoffRatio, r.ExpectancyPct),
		fmt.Sprintf("Kelly Optimal: %.1f%%  (Streak %dW / %dL)", r.KellyPct, r.MaxConsecWins, r.MaxConsecLosses),
	}

	for len(lines) < innerH {
		lines = append(lines, "")
	}
	return s.PaneBlurred.Width(outerW - 2).Height(innerH).Render(strings.Join(lines[:innerH], "\n"))
}

func (m *AppModel) renderBacktestDSLPane(outerW, outerH int) string {
	s := m.styles
	innerW := maxInt(18, outerW-4)
	innerH := maxInt(4, outerH-2)

	st, ok := m.activeStrategy()
	if !ok {
		return s.PaneBlurred.Width(outerW - 2).Height(innerH).Render(s.Muted.Render("Press [n] to author a Quant Strategy."))
	}

	slTxt := "OFF"
	if st.StopLossPct > 0 {
		slTxt = fmt.Sprintf("-%.1f%%", st.StopLossPct)
	}
	tpTxt := "OFF"
	if st.TakeProfitPct > 0 {
		tpTxt = fmt.Sprintf("+%.1f%%", st.TakeProfitPct)
	}

	lines := []string{
		s.PaneTitleBlur.Render("Strategy DSL — ") + s.Accent.Render(st.Name),
		s.Muted.Render(truncateWidth(st.Description, innerW)),
		"",
		s.Positive.Bold(true).Render("ENTRY: ") + s.Bold.Render(truncateWidth(st.EntryRule, maxInt(10, innerW-7))),
		s.Negative.Bold(true).Render("EXIT:  ") + s.Bold.Render(truncateWidth(st.ExitRule, maxInt(10, innerW-7))),
		"",
		s.Secondary.Render(fmt.Sprintf("Capital: $%.0f  •  Fee: %.1f bps  •  Stop: %s  •  Target: %s",
			st.InitialCapital, st.FeeBps, slTxt, tpTxt)),
		s.Muted.Render("DSL: sma ema rsi roc atr macd bb_lower bb_upper prev_highest cross_up cross_down"),
		s.Muted.Render("[e] Edit DSL   [n] +Write New   [x] Delete Custom   [E] Export JSON+CSV"),
	}

	for len(lines) < innerH {
		lines = append(lines, "")
	}
	return s.PaneBlurred.Width(outerW - 2).Height(innerH).Render(strings.Join(lines[:innerH], "\n"))
}

func (m *AppModel) renderBacktestTradesPane(outerW, outerH int) string {
	s := m.styles
	innerW := maxInt(20, outerW-4)
	innerH := maxInt(4, outerH-2)
	bt := m.ws.Backtest

	var tradesCount int
	if bt != nil {
		tradesCount = len(bt.Trades)
	}
	title := s.PaneTitleBlur.Render(fmt.Sprintf("Simulated Trade Ledger (%d)", tradesCount))
	hint := s.Muted.Render("[j/k or Wheel] Scroll")
	gap := maxInt(1, innerW-lipgloss.Width(title)-lipgloss.Width(hint))
	topLine := title + strings.Repeat(" ", gap) + hint

	colHdr := s.TableHeader.Width(innerW).Render(strings.Join([]string{
		padRight("  ENTRY → EXIT", 25),
		padLeft("BARS", 5),
		padLeft("ENTRY $", 9),
		padLeft("EXIT $", 9),
		padLeft("RET%", 8),
		padLeft("NET PNL", 10),
		padRight("REASON", 14),
	}, " "))

	bodyRows := maxInt(1, innerH-3)
	if bt == nil || len(bt.Trades) == 0 {
		empty := lipgloss.Place(innerW, bodyRows, lipgloss.Center, lipgloss.Center, s.Muted.Render("No trades triggered in this timeframe."))
		return s.PaneBlurred.Width(outerW - 2).Height(innerH).Render(lipgloss.JoinVertical(lipgloss.Left, topLine, colHdr, empty))
	}

	total := len(bt.Trades)
	m.btTradeCursor = clampInt(m.btTradeCursor, 0, total-1)
	if m.btTradeCursor < m.btTradeScroll {
		m.btTradeScroll = m.btTradeCursor
	} else if m.btTradeCursor >= m.btTradeScroll+bodyRows {
		m.btTradeScroll = m.btTradeCursor - bodyRows + 1
	}
	m.btTradeScroll = clampInt(m.btTradeScroll, 0, maxInt(0, total-bodyRows))

	var lines []string
	end := minInt(total, m.btTradeScroll+bodyRows)
	for viewIdx := m.btTradeScroll; viewIdx < end; viewIdx++ {
		tr := bt.Trades[total-1-viewIdx]
		sel := viewIdx == m.btTradeCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		dates := fmt.Sprintf("%s%s→%s", prefix, tr.EntryDate, tr.ExitDate)
		retStr := fmt.Sprintf("%+.2f%%", tr.ReturnPct)
		pnlStr := domain.FormatSignedMoney(decimal.NewFromFloat(tr.NetPnL), "USD", false)

		retCell := padLeft(retStr, 8)
		pnlCell := padLeft(truncateWidth(pnlStr, 10), 10)
		if !sel {
			st := s.SignedStyle(tr.NetPnL > 0, tr.NetPnL < 0)
			retCell = st.Render(retCell)
			pnlCell = st.Render(pnlCell)
		}

		row := strings.Join([]string{
			padRight(truncateWidth(dates, 25), 25),
			padLeft(fmt.Sprintf("%dd", tr.BarsHeld), 5),
			padLeft(fmt.Sprintf("$%.2f", tr.EntryPrice), 9),
			padLeft(fmt.Sprintf("$%.2f", tr.ExitPrice), 9),
			retCell,
			pnlCell,
			padRight(truncateWidth(tr.Reason, 14), 14),
		}, " ")
		if sel {
			lines = append(lines, s.RowSelected.Width(innerW).Render(row))
		} else {
			lines = append(lines, row)
		}
	}
	for len(lines) < bodyRows {
		lines = append(lines, "")
	}

	return s.PaneBlurred.Width(outerW - 2).Height(innerH).Render(lipgloss.JoinVertical(lipgloss.Left, topLine, colHdr, strings.Join(lines[:bodyRows], "\n")))
}
