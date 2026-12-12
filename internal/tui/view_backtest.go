package tui

import (
	"fmt"
	"strings"

	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/charmbracelet/lipgloss"
	"github.com/shopspring/decimal"
)

var quantLabModes = []string{
	"TEARSHEET",
	"MONTHLY & MC",
	"5×5 PARAM SWEEP",
	"CROSS-SECTION",
}

func (m *AppModel) renderBacktestTab(bodyW, bodyH int) string {
	ctrlCard := m.renderBacktestControlBar(bodyW)
	ctrlH := lipgloss.Height(ctrlCard)
	remH := maxInt(10, bodyH-ctrlH)

	switch m.quantModeIdx {
	case 1:
		return lipgloss.JoinVertical(lipgloss.Left, ctrlCard, m.renderQuantMonthlyAndMC(bodyW, remH))
	case 2:
		return lipgloss.JoinVertical(lipgloss.Left, ctrlCard, m.renderQuantParamSweep(bodyW, remH))
	case 3:
		return lipgloss.JoinVertical(lipgloss.Left, ctrlCard, m.renderQuantCrossSection(bodyW, remH))
	default:
		return lipgloss.JoinVertical(lipgloss.Left, ctrlCard, m.renderQuantTearsheetView(bodyW, remH))
	}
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

	var modePills []string
	for i, md := range quantLabModes {
		if i == m.quantModeIdx {
			modePills = append(modePills, s.PillActive.Render(md))
		} else {
			modePills = append(modePills, s.PillInactive.Render(md))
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

	row1Left := fmt.Sprintf("%s %s  %s %s  %s %s",
		s.Muted.Render("Sym [f]:"),
		symBadge,
		s.Muted.Render("Win [[/]]:"),
		lipgloss.JoinHorizontal(lipgloss.Center, rangePills...),
		s.Muted.Render("Alpha [,/·]:"),
		s.Accent.Render(stratLabel),
	)
	row1Right := s.Muted.Render("[n] +Write DSL  [e] Edit  [o] Paper Order  [E] Export")

	row2Left := lipgloss.JoinHorizontal(lipgloss.Center, s.Muted.Render("Session [v]: "), lipgloss.JoinHorizontal(lipgloss.Center, modePills...))
	psrNote := ""
	if m.ws.QuantSession != nil && m.ws.Backtest != nil {
		st := m.ws.QuantSession.Stats
		psrNote = fmt.Sprintf("PSR(0) %.1f%% · t=%.2f · IR %.2f · Breakeven %.0f bps",
			st.ProbabilisticSharpe, st.TStatSharpe, st.InformationRatio, st.BreakevenFeeBps)
	}
	row2Right := s.AccentAlt.Render(psrNote)

	content := joinLR(row1Left, row1Right, innerW) + "\n" + joinLR(row2Left, row2Right, innerW)
	return renderPaneBox(s.PaneBlurred, outerW, 4, content)
}

func (m *AppModel) renderQuantTearsheetView(bodyW, remH int) string {
	upperH := maxInt(10, remH*58/100)
	lowerH := maxInt(6, remH-upperH)

	if bodyW >= 96 {
		chartW := bodyW * 58 / 100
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
		return lipgloss.JoinVertical(lipgloss.Left, upper, lower)
	}
	return lipgloss.JoinVertical(
		lipgloss.Left,
		m.renderBacktestChartPane(bodyW, upperH),
		m.renderBacktestTearsheetPane(bodyW, lowerH),
	)
}

func (m *AppModel) renderBacktestChartPane(outerW, outerH int) string {
	s := m.styles
	innerW := maxInt(20, outerW-4)
	innerH := maxInt(5, outerH-2)
	bt := m.ws.Backtest

	legend := lipgloss.JoinHorizontal(
		lipgloss.Center,
		s.PaneTitleFocus.Render(fmt.Sprintf("Equity Curve — %s (%s)  ", m.btSymbol, m.btRange)),
		s.ChartLineStrat.Bold(true).Render("━ Strategy"),
		"  ",
		s.ChartLineBench.Bold(true).Render("─ Buy&Hold"),
	)

	var rightInfo string
	if bt != nil && bt.BarCount > 0 {
		rightInfo = s.Muted.Render(fmt.Sprintf("%s→%s (%db)", bt.StartDate, bt.EndDate, bt.BarCount))
	}
	hdr := joinLR(legend, rightInfo, innerW)

	var chartBody string
	if bt != nil && len(bt.Curve) > 0 {
		chartBody = renderBacktestEquityChart(innerW, maxInt(3, innerH-1), bt.Curve, m.chartStyle, m.ws.Refreshing, m.ws.BacktestErr, s)
	} else {
		chartBody = renderBacktestEquityChart(innerW, maxInt(3, innerH-1), nil, m.chartStyle, m.ws.Refreshing, m.ws.BacktestErr, s)
	}

	return renderPaneBox(s.PaneFocused, outerW, outerH, hdr+"\n"+chartBody)
}

func (m *AppModel) renderBacktestTearsheetPane(outerW, outerH int) string {
	s := m.styles
	innerW := maxInt(18, outerW-4)
	r := m.ws.Backtest

	if r == nil || r.BarCount == 0 {
		msg := "Syncing historical OHLCV bars from server..."
		if m.ws.BacktestErr != "" {
			msg = "⚠ " + m.ws.BacktestErr
		}
		return renderPaneBox(s.PaneBlurred, outerW, outerH, s.PaneTitleBlur.Render("Renaissance Tearsheet")+"\n\n"+s.Muted.Render(msg))
	}

	retStyle := s.SignedStyle(r.TotalReturnPct > 0, r.TotalReturnPct < 0)
	alphaStyle := s.SignedStyle(r.AlphaPct > 0, r.AlphaPct < 0)
	oosStyle := s.SignedStyle(r.OutOfSampleSharpe >= 0.4, r.OutOfSampleSharpe < 0)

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

	var psrLine, capmLine, capLine string
	if m.ws.QuantSession != nil {
		st := m.ws.QuantSession.Stats
		psrLine = fmt.Sprintf("PSR(0) / t-st: %.1f%%  •  t = %+.2f  •  IR %+.2f", st.ProbabilisticSharpe, st.TStatSharpe, st.InformationRatio)
		capmLine = fmt.Sprintf("CAPM α / β:    %+.2f%% ann  •  β = %.2f  •  IC5 %+.2f", st.JensenAlphaAnnPct, st.Beta, st.SignalIC5D)
		capLine = fmt.Sprintf("Turn / Cap:    %.1fx/yr  •  Breakeven %.0f bps", st.AnnualTurnoverX, st.BreakevenFeeBps)
	}

	lines := []string{
		joinLR(s.PaneTitleBlur.Render("Alpha & Significance Tearsheet"), sigStyled, innerW),
		fmt.Sprintf("Final Equity:  %s  (B&H %s)", s.Bold.Render(finalEqStr), s.Muted.Render(benchEqStr)),
		fmt.Sprintf("Total Return:  %s  (B&H %+.2f%%)", retStyle.Bold(true).Render(fmt.Sprintf("%+.2f%%", r.TotalReturnPct)), r.BenchmarkReturnPct),
		fmt.Sprintf("Excess Alpha:  %s   CAGR: %+.2f%%", alphaStyle.Bold(true).Render(fmt.Sprintf("%+.2f%%", r.AlphaPct)), r.CAGRPct),
		fmt.Sprintf("Sharpe / Sort: %s  /  %.2f  (Calmar %.2f)", s.Bold.Render(fmt.Sprintf("%.2f", r.SharpeRatio)), r.SortinoRatio, r.CalmarRatio),
		fmt.Sprintf("Walk-Fwd OOS:  IS %.2f → OOS %s (%+.1f%%)", r.InSampleSharpe, oosStyle.Bold(true).Render(fmt.Sprintf("%.2f", r.OutOfSampleSharpe)), r.OutOfSampleRetPct),
	}
	if psrLine != "" {
		lines = append(lines, psrLine, capmLine)
	}
	lines = append(lines,
		fmt.Sprintf("MaxDD / Ulcer: %s (%dd)  •  UI %.2f", s.Negative.Render(fmt.Sprintf("%.2f%%", r.MaxDrawdownPct)), r.MaxDDDurationDays, r.UlcerIndex),
		fmt.Sprintf("Trades / Win%%: %d (%dW/%dL)  •  Win %.1f%%  •  PF %.2f", r.TotalTrades, r.WinCount, r.LossCount, r.WinRatePct, r.ProfitFactor),
		fmt.Sprintf("Kelly / Exp:   %.1f%%  •  Payoff %.2fx  •  Exp %+.2f%%", r.KellyPct, r.PayoffRatio, r.ExpectancyPct),
	)
	if capLine != "" {
		lines = append(lines, capLine)
	}

	return renderPaneBox(s.PaneBlurred, outerW, outerH, strings.Join(lines, "\n"))
}

func (m *AppModel) renderQuantMonthlyAndMC(bodyW, remH int) string {
	s := m.styles
	qs := m.ws.QuantSession
	if qs == nil || m.ws.Backtest == nil {
		return renderPaneBox(s.PaneFocused, bodyW, remH, s.PaneTitleFocus.Render("Monthly Returns & Monte Carlo")+"\n\n"+s.Muted.Render("Computing statistical session..."))
	}

	topH := maxInt(7, remH*46/100)
	botH := maxInt(6, remH-topH)

	// 1. Top: Hedge-Fund Monthly Returns Tearsheet Table (Year x Jan..Dec + YTD)
	innerW := maxInt(20, bodyW-4)
	monthNames := []string{"JAN", "FEB", "MAR", "APR", "MAY", "JUN", "JUL", "AUG", "SEP", "OCT", "NOV", "DEC"}
	hdr := padRight("YEAR", 6)
	for _, mn := range monthNames {
		hdr += " " + padLeft(mn, 6)
	}
	hdr += "  " + padLeft("YTD", 7)

	mLines := []string{
		joinLR(
			s.PaneTitleFocus.Render(fmt.Sprintf("Monthly Return Matrix — %s (%s)", m.btSymbol, qs.StrategyName)),
			s.Muted.Render("[v] Next Research Mode (5×5 Param Sweep)"),
			innerW,
		),
		renderRowLine(s.TableHeader, hdr, innerW),
	}

	for _, yr := range qs.Monthly {
		row := s.Bold.Render(padRight(fmt.Sprintf("%d", yr.Year), 6))
		for mIdx := 0; mIdx < 12; mIdx++ {
			if !yr.HasMonth[mIdx] {
				row += " " + s.Muted.Render(padLeft("—", 6))
				continue
			}
			v := yr.Months[mIdx]
			txt := fmt.Sprintf("%+.1f", v)
			row += " " + renderHeatCell(v/3.0, txt, 6, false, s)
		}
		ytdTxt := fmt.Sprintf("%+.1f%%", yr.YTDPct)
		row += "  " + renderHeatCell(yr.YTDPct/8.0, ytdTxt, 7, false, s)
		mLines = append(mLines, row)
	}
	topBox := renderPaneBox(s.PaneFocused, bodyW, topH, strings.Join(mLines, "\n"))

	// 2. Bottom Split: Moments & Forward IC (Left) + Block-Bootstrap Monte Carlo (Right)
	st := qs.Stats
	mc := qs.MonteCarlo
	leftW := bodyW / 2
	rightW := bodyW - leftW

	momLines := []string{
		s.PaneTitleBlur.Render("Higher Moments, Serial Structure & Signal IC"),
		fmt.Sprintf("Skewness / Excess Kurtosis:  %+.2f  /  %+.2f", st.Skewness, st.ExcessKurtosis),
		fmt.Sprintf("Tail Ratio (|P95|/|P05|):    %.2fx   (Pos Days %.1f%%)", st.TailRatio, st.PositiveDaysPct),
		fmt.Sprintf("Lag-1 Return Autocorr:       %+.3f", st.Lag1Autocorr),
		fmt.Sprintf("Forward Signal IC (5D/20D):  %+.3f  /  %+.3f", st.SignalIC5D, st.SignalIC20D),
		fmt.Sprintf("Empirical Daily 95%% VaR/ES:  -%.2f%%  /  -%.2f%%", st.VaR95DailyPct, st.CVaR95DailyPct),
		"",
		s.SectionHeader.Render("Active Daily Return Quantiles (%)"),
		fmt.Sprintf("P01 %+.2f · P05 %+.2f · P25 %+.2f · Med %+.2f · P75 %+.2f · P95 %+.2f · P99 %+.2f",
			st.QuantileP01, st.QuantileP05, st.QuantileP25, st.QuantileP50, st.QuantileP75, st.QuantileP95, st.QuantileP99),
	}

	mcLines := []string{
		s.PaneTitleBlur.Render(fmt.Sprintf("Stationary Block-Bootstrap Monte Carlo (%d Paths × %dD)", mc.Paths, mc.HorizonDays)),
		s.Muted.Render("5-day block resampling preserving volatility clustering"),
		"",
		fmt.Sprintf("5th Percentile (Bear Cone):  %s", s.Negative.Bold(true).Render(fmt.Sprintf("%+.1f%%", mc.P05ReturnPct))),
		fmt.Sprintf("50th Percentile (Median):    %s", s.Bold.Render(fmt.Sprintf("%+.1f%%", mc.MedianReturnPct))),
		fmt.Sprintf("95th Percentile (Bull Cone): %s", s.Positive.Bold(true).Render(fmt.Sprintf("%+.1f%%", mc.P95ReturnPct))),
		"",
		fmt.Sprintf("Median Path Max Drawdown:    %.1f%%", mc.MedianMaxDDPct),
		fmt.Sprintf("95%% Confidence Worst DD:     %s", s.Negative.Bold(true).Render(fmt.Sprintf("%.1f%%", mc.P95WorstDDPct))),
		fmt.Sprintf("Probability of 1Y Net Loss:  %.1f%%", mc.ProbLossPct),
	}

	botRow := lipgloss.JoinHorizontal(
		lipgloss.Top,
		renderPaneBox(s.PaneBlurred, leftW, botH, strings.Join(momLines, "\n")),
		renderPaneBox(s.PaneBlurred, rightW, botH, strings.Join(mcLines, "\n")),
	)
	return lipgloss.JoinVertical(lipgloss.Left, topBox, botRow)
}

func (m *AppModel) renderQuantParamSweep(bodyW, remH int) string {
	s := m.styles
	qs := m.ws.QuantSession
	if qs == nil || !qs.Sweep.Available {
		msg := "Active strategy needs at least 2 numeric parameters for 2D perturbation sweep."
		return renderPaneBox(s.PaneFocused, bodyW, remH, s.PaneTitleFocus.Render("2D Parameter Stability Sweep")+"\n\n"+s.Muted.Render(msg))
	}

	sw := qs.Sweep
	leftW := bodyW * 62 / 100
	rightW := bodyW - leftW
	innerLW := maxInt(20, leftW-4)

	buildGridLines := func(title string, grid [5][5]float64) []string {
		colHdr := padRight("R \\ C", 9)
		for c := 0; c < 5; c++ {
			colHdr += " " + padLeft(fmt.Sprintf("%.4g", sw.ColValues[c]), 9)
		}
		out := []string{s.SectionHeader.Render(title), s.Muted.Render(colHdr)}
		for r := 0; r < 5; r++ {
			line := s.Bold.Render(padRight(fmt.Sprintf("%.4g", sw.RowValues[r]), 9))
			for c := 0; c < 5; c++ {
				v := grid[r][c]
				isBase := r == sw.BaseRowIdx && c == sw.BaseColIdx
				txt := fmt.Sprintf("%+.2f", v)
				if isBase {
					txt = "★" + txt
				}
				line += " " + renderHeatCell(v, txt, 9, isBase, s)
			}
			out = append(out, line)
		}
		return out
	}

	var leftLines []string
	leftLines = append(leftLines,
		joinLR(
			s.PaneTitleFocus.Render("2D Parameter Perturbation Surface (25 Backtests)"),
			s.Muted.Render("★ = Current Parameter Baseline"),
			innerLW,
		),
		s.Muted.Render(fmt.Sprintf("Rows: %s   │   Cols: %s", sw.RowParamLabel, sw.ColParamLabel)),
		"",
	)
	leftLines = append(leftLines, buildGridLines("Full-Sample Sharpe Ratio Surface", sw.SharpeGrid)...)
	leftLines = append(leftLines, "")
	leftLines = append(leftLines, buildGridLines("Walk-Forward Out-of-Sample (30% OOS) Sharpe Surface", sw.OOSSharpeGrid)...)

	var verdictBadge string
	switch {
	case sw.PlateauScorePct >= 68:
		verdictBadge = s.ChipBuy.Render(" " + sw.OverfitVerdict + " ")
	case sw.PlateauScorePct >= 42:
		verdictBadge = s.PillActive.Render(" " + sw.OverfitVerdict + " ")
	default:
		verdictBadge = s.ChipExit.Render(sw.OverfitVerdict)
	}

	rightLines := []string{
		s.PaneTitleBlur.Render("Overfitting & Plateau Diagnostics"),
		"",
		verdictBadge,
		"",
		fmt.Sprintf("Plateau Stability Score:  %s / 100%%", s.Bold.Render(fmt.Sprintf("%.1f%%", sw.PlateauScorePct))),
		fmt.Sprintf("Profitable Grid Cells:    %d / 25 (%.0f%%)", sw.ProfitableCells, float64(sw.ProfitableCells)*4.0),
		fmt.Sprintf("Positive OOS Sharpe:      %d / 25 (%.0f%%)", sw.PositiveOOSCells, float64(sw.PositiveOOSCells)*4.0),
		"",
		s.SectionHeader.Render("Baseline vs Grid Optimum"),
		fmt.Sprintf("Baseline [★]:  (%.4g, %.4g) → Sharpe %+.2f",
			sw.RowValues[sw.BaseRowIdx], sw.ColValues[sw.BaseColIdx], sw.SharpeGrid[sw.BaseRowIdx][sw.BaseColIdx]),
		fmt.Sprintf("Peak Cell:     (%.4g, %.4g) → Sharpe %+.2f",
			sw.RowValues[sw.BestRowIdx], sw.ColValues[sw.BestColIdx], sw.BestSharpe),
		"",
		s.Secondary.Render("Interpretation:"),
		s.Muted.Render("• Plateau ≥ 68%: broad parameter neighborhood works out-of-sample (low curve-fit risk)."),
		s.Muted.Render("• Plateau < 42%: fragile parameter spike — avoid deploying without structural filter."),
	}

	return lipgloss.JoinHorizontal(
		lipgloss.Top,
		renderPaneBox(s.PaneFocused, leftW, remH, strings.Join(leftLines, "\n")),
		renderPaneBox(s.PaneBlurred, rightW, remH, strings.Join(rightLines, "\n")),
	)
}

func (m *AppModel) renderQuantCrossSection(bodyW, remH int) string {
	s := m.styles
	qs := m.ws.QuantSession
	if qs == nil || qs.CrossSection.UniverseCount == 0 {
		return renderPaneBox(s.PaneFocused, bodyW, remH, s.PaneTitleFocus.Render("Cross-Sectional Universe Alpha")+"\n\n"+s.Muted.Render("Warming multi-asset OHLCV cache..."))
	}

	cs := qs.CrossSection
	leftW := bodyW * 64 / 100
	rightW := bodyW - leftW
	innerLW := maxInt(20, leftW-4)
	innerLH := maxInt(5, remH-2)

	topLine := joinLR(
		s.PaneTitleFocus.Render(fmt.Sprintf("Cross-Sectional Universe Leaderboard (%d Assets)", cs.UniverseCount)),
		s.Muted.Render("[j/k] Scroll  •  [Enter] Load Asset Tearsheet"),
		innerLW,
	)
	colHdr := renderRowLine(s.TableHeader, strings.Join([]string{
		padRight("  SYM", 8),
		padLeft("STRAT%", 9),
		padLeft("B&H%", 9),
		padLeft("ALPHA%", 9),
		padLeft("SHARPE", 8),
		padLeft("OOS SR", 8),
		padLeft("MAX DD", 8),
		padRight("SIGNAL", 16),
	}, " "), innerLW)

	bodyRows := maxInt(1, innerLH-3)
	m.csCursor = clampInt(m.csCursor, 0, len(cs.Assets)-1)
	if m.csCursor < m.csScroll {
		m.csScroll = m.csCursor
	} else if m.csCursor >= m.csScroll+bodyRows {
		m.csScroll = m.csCursor - bodyRows + 1
	}
	m.csScroll = clampInt(m.csScroll, 0, maxInt(0, len(cs.Assets)-bodyRows))

	tLines := []string{topLine, colHdr}
	end := minInt(len(cs.Assets), m.csScroll+bodyRows)
	for i := m.csScroll; i < end; i++ {
		a := cs.Assets[i]
		sel := i == m.csCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		alphaCell := padLeft(fmt.Sprintf("%+.1f%%", a.AlphaPct), 9)
		srCell := padLeft(fmt.Sprintf("%+.2f", a.SharpeRatio), 8)
		if !sel {
			alphaCell = s.SignedStyle(a.AlphaPct > 0, a.AlphaPct < 0).Render(alphaCell)
			srCell = s.SignedStyle(a.SharpeRatio > 0, a.SharpeRatio < 0).Render(srCell)
		}
		row := strings.Join([]string{
			padRight(prefix+truncateWidth(a.Symbol, 6), 8),
			padLeft(fmt.Sprintf("%+.1f%%", a.ReturnPct), 9),
			padLeft(fmt.Sprintf("%+.1f%%", a.BenchmarkPct), 9),
			alphaCell,
			srCell,
			padLeft(fmt.Sprintf("%+.2f", a.OOSSharpe), 8),
			padLeft(fmt.Sprintf("%.1f%%", a.MaxDDPct), 8),
			padRight(truncateWidth(a.CurrentSignal, 16), 16),
		}, " ")
		if sel {
			tLines = append(tLines, renderRowLine(s.RowCursor, row, innerLW))
		} else {
			tLines = append(tLines, row)
		}
	}

	ewStyle := s.SignedStyle(cs.EqualWeightSharpe > 0, cs.EqualWeightSharpe < 0)
	rightLines := []string{
		s.PaneTitleBlur.Render("Equal-Weight Multi-Asset Book"),
		s.Muted.Render("Fundamental Law: IR ≈ IC · √Breadth"),
		"",
		fmt.Sprintf("Universe Breadth (N):    %d instruments", cs.UniverseCount),
		fmt.Sprintf("EW Book Sharpe / Sort:   %s  /  %.2f", ewStyle.Bold(true).Render(fmt.Sprintf("%+.2f", cs.EqualWeightSharpe)), cs.EqualWeightSortino),
		fmt.Sprintf("EW Book Return:          %+.2f%%", cs.EqualWeightReturnPct),
		fmt.Sprintf("EW Book Excess Alpha:    %+.2f%%", cs.EqualWeightAlphaPct),
		fmt.Sprintf("EW Book Max Drawdown:    %.2f%%", cs.EqualWeightMaxDDPct),
		"",
		s.SectionHeader.Render("Cross-Sectional Breadth"),
		fmt.Sprintf("Positive Sharpe Assets:  %d / %d (%.0f%%)",
			cs.PositiveSharpeCount, cs.UniverseCount, float64(cs.PositiveSharpeCount)/float64(cs.UniverseCount)*100.0),
		fmt.Sprintf("Beat Buy&Hold (Alpha>0): %d / %d (%.0f%%)",
			cs.BeatBenchmarkCount, cs.UniverseCount, cs.HitRatePct),
		fmt.Sprintf("Mean Single-Asset SR:    %+.2f", cs.MeanAssetSharpe),
		fmt.Sprintf("Median Excess Alpha:     %+.2f%%", cs.MedianAssetAlphaPct),
	}

	return lipgloss.JoinHorizontal(
		lipgloss.Top,
		renderPaneBox(s.PaneFocused, leftW, remH, strings.Join(tLines, "\n")),
		renderPaneBox(s.PaneBlurred, rightW, remH, strings.Join(rightLines, "\n")),
	)
}

func (m *AppModel) renderBacktestDSLPane(outerW, outerH int) string {
	s := m.styles
	innerW := maxInt(18, outerW-4)

	st, ok := m.activeStrategy()
	if !ok {
		return renderPaneBox(s.PaneBlurred, outerW, outerH, s.Muted.Render("Press [n] to author a Quant Strategy."))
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
		s.Positive.Bold(true).Render("ENTRY: ") + s.Bold.Render(truncateWidth(st.EntryRule, maxInt(10, innerW-7))),
		s.Negative.Bold(true).Render("EXIT:  ") + s.Bold.Render(truncateWidth(st.ExitRule, maxInt(10, innerW-7))),
		s.Secondary.Render(fmt.Sprintf("Cap: $%.0f · Fee: %.1f bps · Stop: %s · Target: %s",
			st.InitialCapital, st.FeeBps, slTxt, tpTxt)),
		s.Muted.Render("[v] Modes: Tearsheet · Monthly/MC · 5×5 Sweep · Cross-Section"),
		s.Muted.Render("[e] Edit DSL   [n] +New   [o] Stage Paper Order   [E] Export"),
	}
	return renderPaneBox(s.PaneBlurred, outerW, outerH, strings.Join(lines, "\n"))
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
	topLine := joinLR(
		s.PaneTitleBlur.Render(fmt.Sprintf("Simulated Trade Ledger (%d)", tradesCount)),
		s.Muted.Render("[j/k or Wheel] Scroll"),
		innerW,
	)

	reasonW := maxInt(6, innerW-72)
	colHdr := renderRowLine(s.TableHeader, strings.Join([]string{
		padRight("  ENTRY → EXIT", 25),
		padLeft("BARS", 5),
		padLeft("ENTRY $", 9),
		padLeft("EXIT $", 9),
		padLeft("RET%", 8),
		padLeft("NET PNL", 10),
		padRight("REASON", reasonW),
	}, " "), innerW)

	bodyRows := maxInt(1, innerH-3)
	if bt == nil || len(bt.Trades) == 0 {
		return renderPaneBox(s.PaneBlurred, outerW, outerH, topLine+"\n"+colHdr+"\n  "+s.Muted.Render("No trades triggered in this timeframe."))
	}

	total := len(bt.Trades)
	m.btTradeCursor = clampInt(m.btTradeCursor, 0, total-1)
	if m.btTradeCursor < m.btTradeScroll {
		m.btTradeScroll = m.btTradeCursor
	} else if m.btTradeCursor >= m.btTradeScroll+bodyRows {
		m.btTradeScroll = m.btTradeCursor - bodyRows + 1
	}
	m.btTradeScroll = clampInt(m.btTradeScroll, 0, maxInt(0, total-bodyRows))

	lines := []string{topLine, colHdr}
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
			padRight(truncateWidth(tr.Reason, reasonW), reasonW),
		}, " ")
		if sel {
			lines = append(lines, renderRowLine(s.RowSelected, row, innerW))
		} else {
			lines = append(lines, row)
		}
	}

	return renderPaneBox(s.PaneBlurred, outerW, outerH, strings.Join(lines, "\n"))
}
