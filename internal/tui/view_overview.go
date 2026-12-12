package tui

import (
	"fmt"
	"strings"

	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/charmbracelet/lipgloss"
	"github.com/shopspring/decimal"
)

func (m *AppModel) renderOverviewTab(bodyW, bodyH int) string {
	kpiRow := m.renderOverviewKPIRow(bodyW)
	kpiH := lipgloss.Height(kpiRow)

	showBottomStrip := bodyH >= 22
	stripH := 0
	var bottomStrip string
	if showBottomStrip {
		stripH = 7
		bottomStrip = m.renderOverviewBottomRow(bodyW, stripH)
	}

	chartOuterH := maxInt(8, bodyH-kpiH-stripH)
	chartCard := m.renderOverviewChartCard(bodyW, chartOuterH)

	if showBottomStrip {
		return lipgloss.JoinVertical(lipgloss.Left, kpiRow, chartCard, bottomStrip)
	}
	return lipgloss.JoinVertical(lipgloss.Left, kpiRow, chartCard)
}

func (m *AppModel) renderOverviewKPIRow(totalW int) string {
	s := m.styles
	globalSum := m.ws.GlobalSummary
	ccy := m.ws.BaseCurrency

	nwVal := domain.FormatMoney(globalSum.TotalNetWorth, ccy, m.privacy)
	dayDelta := fmt.Sprintf("%s (%s 1D)",
		domain.FormatSignedMoney(globalSum.DayChangeBase, ccy, m.privacy),
		domain.FormatPct(globalSum.DayChangePct, true),
	)
	dayStyle := s.SignedStyle(globalSum.DayChangeBase.IsPositive(), globalSum.DayChangeBase.IsNegative())

	invVal := domain.FormatMoney(globalSum.TotalInvested, ccy, m.privacy)
	invSub := fmt.Sprintf("%s of net worth", domain.FormatPct(globalSum.InvestedPct, false))
	if globalSum.TotalUnrealPL != nil {
		plStr := domain.FormatSignedMoney(*globalSum.TotalUnrealPL, ccy, m.privacy)
		if globalSum.TotalUnrealPLPct != nil {
			plStr += " (" + domain.FormatPct(*globalSum.TotalUnrealPLPct, true) + ")"
		}
		plStyle := s.SignedStyle(globalSum.TotalUnrealPL.IsPositive(), globalSum.TotalUnrealPL.IsNegative())
		invSub = plStyle.Render(plStr + " P&L")
	} else {
		invSub = s.Muted.Render(invSub)
	}

	cashVal := domain.FormatMoney(globalSum.TotalCash, ccy, m.privacy)
	cashSub := s.Muted.Render(fmt.Sprintf("%s reserve · %d accounts",
		domain.FormatPct(globalSum.CashPct, false),
		len(m.ws.Accounts),
	))

	// Card 4: Risk Pulse (VaR 95% / Beta) or Top Mover
	rk := m.ws.PortfolioRisk
	pulseVal := fmt.Sprintf("%d Positions", len(globalSum.Holdings))
	pulseSub := s.Muted.Render("[D] Demo Tour  •  [3] Discover")
	if rk.HasData {
		varMoney := domain.FormatMoney(decimal.NewFromFloat(rk.VaR95DailyBase), ccy, m.privacy)
		pulseVal = fmt.Sprintf("VaR95 %s (-%.2f%%)", varMoney, rk.VaR95DailyPct)
		if rk.HasBenchmark {
			pulseSub = s.Secondary.Render(fmt.Sprintf("Beta %.2f vs SPY · Sharpe %.2f", rk.BetaSPY, rk.SharpeRatio))
		} else {
			pulseSub = s.Secondary.Render(fmt.Sprintf("Ann Vol %.1f%% · Sharpe %.2f", rk.AnnualVolPct, rk.SharpeRatio))
		}
	}

	if totalW < 92 {
		halfW := maxInt(22, totalW/2)
		c1 := renderStatCard(halfW, "TOTAL NET WORTH", nwVal, dayStyle.Render(dayDelta), true, s)
		c2 := renderStatCard(totalW-halfW, "INVESTED / CASH", invVal+" / "+cashVal, invSub, false, s)
		return lipgloss.JoinHorizontal(lipgloss.Top, c1, c2)
	}

	w1 := totalW / 4
	w2 := totalW / 4
	w3 := totalW / 4
	w4 := totalW - w1 - w2 - w3

	c1 := renderStatCard(w1, "TOTAL NET WORTH", nwVal, dayStyle.Render(dayDelta), true, s)
	c2 := renderStatCard(w2, "INVESTED EQUITY", invVal, invSub, false, s)
	c3 := renderStatCard(w3, "LIQUID CASH", cashVal, cashSub, false, s)
	c4 := renderStatCard(w4, "RISK & BETA PULSE", pulseVal, pulseSub, false, s)
	return lipgloss.JoinHorizontal(lipgloss.Top, c1, c2, c3, c4)
}

func renderStatCard(outerW int, label, value, subline string, highlight bool, s Styles) string {
	innerW := maxInt(12, outerW-6)
	box := s.Card
	if highlight {
		box = s.CardFocused
	}
	content := strings.Join([]string{
		s.CardLabel.Render(truncateWidth(label, innerW)),
		s.CardValue.Render(truncateWidth(value, innerW)),
		truncateANSIOrPlain(subline, innerW),
	}, "\n")
	return box.Width(outerW - 2).Render(content)
}

func (m *AppModel) renderOverviewChartCard(outerW, outerH int) string {
	s := m.styles
	innerW := maxInt(20, outerW-4)
	innerH := maxInt(5, outerH-2)
	hist := m.ws.GlobalHistory
	ccy := m.ws.BaseCurrency

	var pills []string
	for _, r := range domain.AllTimeRanges {
		if r == m.timeRange {
			pills = append(pills, s.PillActive.Render(string(r)))
		} else {
			pills = append(pills, s.PillInactive.Render(string(r)))
		}
	}
	rangeBar := lipgloss.JoinHorizontal(lipgloss.Center, pills...)

	chgStyle := s.SignedStyle(hist.ChangeBase.IsPositive(), hist.ChangeBase.IsNegative())
	rangeDelta := chgStyle.Render(fmt.Sprintf("  %s (%s %s)",
		domain.FormatSignedMoney(hist.ChangeBase, ccy, m.privacy),
		domain.FormatPct(hist.ChangePct, true),
		m.timeRange,
	))

	leftHdr := lipgloss.JoinHorizontal(
		lipgloss.Center,
		s.PaneTitleFocus.Render("Net Worth Trajectory  "),
		rangeBar,
		rangeDelta,
	)

	rightTag := s.Muted.Render("[ / ] Horizon  •  g Braille/Arc  •  E Export CSV/JSON")
	if hist.HasEstimated && len(m.ws.Accounts) > 0 {
		if hist.FirstSnapshotDate != "" {
			rightTag = s.Muted.Render(fmt.Sprintf("Backfilled pre-%s  •  [/] Horizon", hist.FirstSnapshotDate))
		} else {
			rightTag = s.Muted.Render("Historical backfill  •  [/] Horizon")
		}
	}

	gap := maxInt(1, innerW-lipgloss.Width(leftHdr)-lipgloss.Width(rightTag))
	hdr := leftHdr
	if lipgloss.Width(leftHdr)+lipgloss.Width(rightTag)+1 <= innerW {
		hdr = leftHdr + strings.Repeat(" ", gap) + rightTag
	}

	chartBody := renderNetWorthChart(
		innerW,
		maxInt(3, innerH-1),
		hist,
		ccy,
		m.privacy,
		m.chartStyle,
		len(m.ws.Accounts) > 0,
		s,
	)

	return s.PaneFocused.Width(outerW - 2).Height(innerH).Render(hdr + "\n" + chartBody)
}

func (m *AppModel) renderOverviewBottomRow(totalW, outerH int) string {
	if totalW < 96 {
		return m.renderOverviewAllocationPane(totalW, outerH)
	}
	leftW := totalW * 54 / 100
	rightW := totalW - leftW
	return lipgloss.JoinHorizontal(
		lipgloss.Top,
		m.renderOverviewAllocationPane(leftW, outerH),
		m.renderOverviewRiskPane(rightW, outerH),
	)
}

func (m *AppModel) renderOverviewAllocationPane(outerW, outerH int) string {
	s := m.styles
	innerW := maxInt(20, outerW-4)
	innerH := maxInt(3, outerH-2)
	sum := m.ws.GlobalSummary

	barW := clampInt(innerW-34, 12, 42)
	invBlocks := 0
	if sum.TotalNetWorth.IsPositive() {
		pct := sum.InvestedPct.InexactFloat64() / 100.0
		invBlocks = clampInt(int(pct*float64(barW)+0.5), 0, barW)
	}
	cashBlocks := barW - invBlocks
	allocBar := s.Accent.Render(strings.Repeat("━", invBlocks)) + s.Muted.Render(strings.Repeat("─", cashBlocks))

	hdr := fmt.Sprintf("%s  %s  %s",
		s.PaneTitleBlur.Render("Allocation"),
		allocBar,
		s.Secondary.Render(fmt.Sprintf("Eq %s · Cash %s",
			domain.FormatPct(sum.InvestedPct, false),
			domain.FormatPct(sum.CashPct, false),
		)),
	)

	var chips []string
	for i := 0; i < minInt(4, len(sum.Holdings)); i++ {
		h := sum.Holdings[i]
		st := s.SignedStyle(h.DayChangePct.IsPositive(), h.DayChangePct.IsNegative())
		chips = append(chips, fmt.Sprintf("%s %s (%s)",
			s.Bold.Render(h.Symbol),
			s.Secondary.Render(domain.FormatPct(h.WeightNetWorth, false)),
			st.Render(domain.FormatPct(h.DayChangePct, true)),
		))
	}
	line2 := s.Muted.Render("No stock positions yet — press [D] Demo Tour or [s] Add Stock.")
	if len(chips) > 0 {
		line2 = "Leaders: " + strings.Join(chips, "  •  ")
	}

	line3 := s.Muted.Render("Type [/] or [:] for Bloomberg <GO> Omnibox (e.g. NVDA, TSLA, DEMO, EXPORT)")
	line4 := s.Muted.Render("Click top tabs with mouse or press 1..5 to switch workspaces")

	lines := []string{hdr, line2, line3, line4}
	for len(lines) < innerH {
		lines = append(lines, "")
	}
	return s.PaneBlurred.Width(outerW - 2).Height(innerH).Render(strings.Join(lines[:innerH], "\n"))
}

func (m *AppModel) renderOverviewRiskPane(outerW, outerH int) string {
	s := m.styles
	innerW := maxInt(20, outerW-4)
	innerH := maxInt(3, outerH-2)
	rk := m.ws.PortfolioRisk
	ccy := m.ws.BaseCurrency

	title := s.PaneTitleBlur.Render("Institutional Risk & Concentration")
	regime := s.AccentAlt.Render(rk.RiskRegime)
	gap := maxInt(1, innerW-lipgloss.Width(title)-lipgloss.Width(regime))
	hdr := title
	if lipgloss.Width(title)+lipgloss.Width(regime)+1 <= innerW {
		hdr = title + strings.Repeat(" ", gap) + regime
	}

	if !rk.HasData {
		lines := []string{
			hdr,
			s.Muted.Render("Add equity holdings (or press [D] Demo Tour) to compute:"),
			s.Muted.Render("• 95% Daily VaR & Expected Shortfall (CVaR)"),
			s.Muted.Render("• Portfolio Beta vs SPY, Sharpe, HHI & Pairwise Correlation"),
		}
		for len(lines) < innerH {
			lines = append(lines, "")
		}
		return s.PaneBlurred.Width(outerW - 2).Height(innerH).Render(strings.Join(lines[:innerH], "\n"))
	}

	varStr := domain.FormatMoney(decimal.NewFromFloat(rk.VaR95DailyBase), ccy, m.privacy)
	cvarStr := domain.FormatMoney(decimal.NewFromFloat(rk.CVaR95DailyBase), ccy, m.privacy)
	betaTxt := "—"
	if rk.HasBenchmark {
		betaTxt = fmt.Sprintf("%.2f (ρ=%.2f)", rk.BetaSPY, rk.CorrSPY)
	}

	lines := []string{
		hdr,
		fmt.Sprintf("95%% 1D VaR / CVaR: %s (-%.2f%%)  /  %s (-%.2f%%)",
			s.Negative.Bold(true).Render(varStr), rk.VaR95DailyPct, cvarStr, rk.CVaR95DailyPct),
		fmt.Sprintf("Beta vs SPY: %s   •   Vol: %.1f%%   •   Sharpe: %.2f",
			s.Bold.Render(betaTxt), rk.AnnualVolPct, rk.SharpeRatio),
		fmt.Sprintf("Top-3 Conc: %.1f%%   •   Eff. Positions: %.1f   •   Avg Corr: %.2f",
			rk.Top3ConcentrationPct, rk.EffectivePositions, rk.AvgPairwiseCorr),
	}
	for len(lines) < innerH {
		lines = append(lines, "")
	}
	return s.PaneBlurred.Width(outerW - 2).Height(innerH).Render(strings.Join(lines[:innerH], "\n"))
}
