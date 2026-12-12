package tui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/JasonHonKL/Myrida/internal/quant"
	"github.com/charmbracelet/lipgloss"
	"github.com/shopspring/decimal"
)

var riskSortModes = []string{"Risk%", "Vol%", "Beta", "Weight%", "Liq(d)"}

func (m *AppModel) renderRiskTab(bodyW, bodyH int) string {
	kpi := m.renderRiskKPIRow(bodyW)
	kpiH := lipgloss.Height(kpi)
	remH := maxInt(10, bodyH-kpiH)

	upperH := maxInt(8, remH*54/100)
	lowerH := maxInt(6, remH-upperH)

	if bodyW >= 96 {
		leftW := bodyW * 58 / 100
		rightW := bodyW - leftW
		upper := lipgloss.JoinHorizontal(
			lipgloss.Top,
			m.renderRiskContributionsPane(leftW, upperH),
			m.renderRiskFactorAndStressPane(rightW, upperH),
		)
		lower := lipgloss.JoinHorizontal(
			lipgloss.Top,
			m.renderRiskCorrelationPane(leftW, lowerH),
			m.renderRiskTailDaysPane(rightW, lowerH),
		)
		return lipgloss.JoinVertical(lipgloss.Left, kpi, upper, lower)
	}

	return lipgloss.JoinVertical(
		lipgloss.Left,
		kpi,
		m.renderRiskContributionsPane(bodyW, upperH),
		m.renderRiskFactorAndStressPane(bodyW, lowerH),
	)
}

func (m *AppModel) renderRiskKPIRow(totalW int) string {
	s := m.styles
	rk := m.ws.PortfolioRisk
	ra := m.ws.RiskAnalytics
	ccy := m.ws.BaseCurrency

	volTxt := fmt.Sprintf("%.2f%%", ra.ExAnteVolPct)
	teTxt := s.Muted.Render(fmt.Sprintf("Track Err %.2f%% · %dd", ra.TrackingErrorPct, ra.SampleDays))

	varMoney := domain.FormatMoney(decimal.NewFromFloat(rk.VaR95DailyBase), ccy, m.privacy)
	cvarMoney := domain.FormatMoney(decimal.NewFromFloat(rk.CVaR95DailyBase), ccy, m.privacy)
	varVal := fmt.Sprintf("%s (-%.2f%%)", varMoney, rk.VaR95DailyPct)
	varSub := s.Negative.Render(fmt.Sprintf("CVaR95 %s (-%.2f%%)", cvarMoney, rk.CVaR95DailyPct))

	betaVal := fmt.Sprintf("%.2f vs SPY", rk.BetaSPY)
	betaSub := s.Secondary.Render(fmt.Sprintf("ρ=%.2f · Sharpe %.2f", rk.CorrSPY, rk.SharpeRatio))

	concVal := fmt.Sprintf("Eff N %.1f", rk.EffectivePositions)
	concSub := s.AccentAlt.Render(fmt.Sprintf("Top-3 %.1f%% · %s", rk.Top3ConcentrationPct, rk.RiskRegime))

	if totalW < 92 {
		half := totalW / 2
		c1 := renderStatCard(half, "EX-ANTE COVAR VOL", volTxt, teTxt, true, s)
		c2 := renderStatCard(totalW-half, "95% 1D VAR / CVAR", varVal, varSub, false, s)
		return lipgloss.JoinHorizontal(lipgloss.Top, c1, c2)
	}

	w := totalW / 4
	c1 := renderStatCard(w, "EX-ANTE COVAR VOL", volTxt, teTxt, true, s)
	c2 := renderStatCard(w, "95% 1D VAR / CVAR", varVal, varSub, false, s)
	c3 := renderStatCard(w, "MARKET BETA & SHARPE", betaVal, betaSub, false, s)
	c4 := renderStatCard(totalW-3*w, "HHI DIVERSIFICATION", concVal, concSub, false, s)
	return lipgloss.JoinHorizontal(lipgloss.Top, c1, c2, c3, c4)
}

func (m *AppModel) renderRiskContributionsPane(outerW, outerH int) string {
	s := m.styles
	innerW := maxInt(20, outerW-4)
	innerH := maxInt(4, outerH-2)
	ra := m.ws.RiskAnalytics

	sortMode := riskSortModes[clampInt(m.riskSortIdx, 0, len(riskSortModes)-1)]
	topLine := joinLR(
		s.PaneTitleFocus.Render("Marginal Covariance Risk Attribution"),
		s.Muted.Render(fmt.Sprintf("Sort [o]: %s  •  [Enter/i] <DES>", sortMode)),
		innerW,
	)

	colHdr := renderRowLine(s.TableHeader, strings.Join([]string{
		padRight("  SYM", 8),
		padLeft("WEIGHT", 8),
		padLeft("RISK%", 8),
		padLeft("ANN VOL", 8),
		padLeft("BETA", 7),
		padLeft("ADV($)", 10),
		padLeft("LIQ", 7),
	}, " "), innerW)

	if !ra.HasData || len(ra.Contributions) == 0 {
		msg := s.Muted.Render("Add stock holdings (or press [D] Demo Tour) to compute covariance risk attribution.")
		return renderPaneBox(s.PaneFocused, outerW, outerH, topLine+"\n"+colHdr+"\n\n  "+msg)
	}

	rows := append([]quant.RiskContribution(nil), ra.Contributions...)
	sort.SliceStable(rows, func(i, j int) bool {
		switch sortMode {
		case "Vol%":
			return rows[i].AnnVolPct > rows[j].AnnVolPct
		case "Beta":
			return rows[i].BetaSPY > rows[j].BetaSPY
		case "Weight%":
			return rows[i].WeightPct > rows[j].WeightPct
		case "Liq(d)":
			return rows[i].DaysToLiquidate > rows[j].DaysToLiquidate
		default:
			return rows[i].RiskContributionPct > rows[j].RiskContributionPct
		}
	})

	bodyRows := maxInt(1, innerH-3)
	m.riskCursor = clampInt(m.riskCursor, 0, len(rows)-1)
	if m.riskCursor < m.riskScroll {
		m.riskScroll = m.riskCursor
	} else if m.riskCursor >= m.riskScroll+bodyRows {
		m.riskScroll = m.riskCursor - bodyRows + 1
	}
	m.riskScroll = clampInt(m.riskScroll, 0, maxInt(0, len(rows)-bodyRows))

	lines := []string{topLine, colHdr}
	end := minInt(len(rows), m.riskScroll+bodyRows)
	for i := m.riskScroll; i < end; i++ {
		r := rows[i]
		sel := i == m.riskCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		advStr := domain.FormatCompactMoney(decimal.NewFromFloat(r.ADVBase), m.ws.BaseCurrency, false)
		liqStr := "<0.01d"
		if r.DaysToLiquidate >= 0.01 {
			liqStr = fmt.Sprintf("%.2fd", r.DaysToLiquidate)
		}
		row := strings.Join([]string{
			padRight(prefix+truncateWidth(r.Symbol, 6), 8),
			padLeft(fmt.Sprintf("%.1f%%", r.WeightPct), 8),
			padLeft(fmt.Sprintf("%.1f%%", r.RiskContributionPct), 8),
			padLeft(fmt.Sprintf("%.1f%%", r.AnnVolPct), 8),
			padLeft(fmt.Sprintf("%.2f", r.BetaSPY), 7),
			padLeft(truncateWidth(advStr, 10), 10),
			padLeft(truncateWidth(liqStr, 7), 7),
		}, " ")
		if sel {
			lines = append(lines, renderRowLine(s.RowCursor, row, innerW))
		} else {
			lines = append(lines, row)
		}
	}
	return renderPaneBox(s.PaneFocused, outerW, outerH, strings.Join(lines, "\n"))
}

func (m *AppModel) renderRiskFactorAndStressPane(outerW, outerH int) string {
	s := m.styles
	innerW := maxInt(18, outerW-4)
	ra := m.ws.RiskAnalytics
	ccy := m.ws.BaseCurrency

	var lines []string
	lines = append(lines, s.PaneTitleBlur.Render("Multi-Factor Betas & Daily Attribution"))

	if len(ra.FactorNames) > 0 {
		var chips []string
		for _, fn := range ra.FactorNames {
			chips = append(chips, fmt.Sprintf("%s %.2f", s.Bold.Render(fn), ra.FactorBetas[fn]))
		}
		lines = append(lines, strings.Join(chips, "  ·  "))
	} else {
		lines = append(lines, s.Muted.Render("Factor betas warming up..."))
	}

	if ra.FactorPnL.HasData {
		expStr := domain.FormatSignedMoney(decimal.NewFromFloat(ra.FactorPnL.ExplainedBase), ccy, m.privacy)
		resStr := domain.FormatSignedMoney(decimal.NewFromFloat(ra.FactorPnL.ResidualBase), ccy, m.privacy)
		resStyle := s.SignedStyle(ra.FactorPnL.ResidualBase > 0, ra.FactorPnL.ResidualBase < 0)
		lines = append(lines,
			fmt.Sprintf("Explained Factor P&L: %s (%+.2f%%)", expStr, ra.FactorPnL.ExplainedPct),
			fmt.Sprintf("Idiosyncratic Alpha:  %s", resStyle.Bold(true).Render(fmt.Sprintf("%s (%+.2f%%)", resStr, ra.FactorPnL.ResidualPct))),
		)
	}

	lines = append(lines, "", s.SectionHeader.Render("Historical Macro Stress Scenarios"))
	if len(ra.Scenarios) == 0 {
		lines = append(lines, s.Muted.Render("No stress scenarios computed yet."))
	} else {
		for _, sc := range ra.Scenarios {
			pnlMoney := domain.FormatSignedMoney(decimal.NewFromFloat(sc.EstimatedPnLBase), ccy, m.privacy)
			st := s.SignedStyle(sc.EstimatedPnLPct > 0, sc.EstimatedPnLPct < 0)
			right := st.Bold(true).Render(fmt.Sprintf("%s (%+.1f%%)", pnlMoney, sc.EstimatedPnLPct))
			lines = append(lines, joinLR("• "+sc.Name, right, innerW))
		}
	}

	return renderPaneBox(s.PaneBlurred, outerW, outerH, strings.Join(lines, "\n"))
}

func (m *AppModel) renderRiskCorrelationPane(outerW, outerH int) string {
	s := m.styles
	ra := m.ws.RiskAnalytics

	var lines []string
	lines = append(lines, s.PaneTitleBlur.Render("Pairwise Asset Correlation Matrix (ρ)"))

	syms := ra.CorrelationSymbols
	mat := ra.CorrelationMatrix
	maxN := minInt(7, len(syms))
	if maxN == 0 || len(mat) < maxN {
		lines = append(lines, "", s.Muted.Render("Need 2+ holdings with OHLCV history to render correlation matrix."))
		return renderPaneBox(s.PaneBlurred, outerW, outerH, strings.Join(lines, "\n"))
	}

	hdr := padRight("", 7)
	for j := 0; j < maxN; j++ {
		hdr += " " + padLeft(truncateWidth(syms[j], 6), 6)
	}
	lines = append(lines, s.Muted.Render(hdr))

	for i := 0; i < maxN; i++ {
		rowStr := s.Bold.Render(padRight(truncateWidth(syms[i], 6), 7))
		for j := 0; j < maxN && j < len(mat[i]); j++ {
			v := mat[i][j]
			cellTxt := fmt.Sprintf("%+.2f", v)
			if i == j {
				rowStr += " " + s.Muted.Render(padLeft("1.00", 6))
			} else if v >= 0.72 {
				rowStr += " " + s.Negative.Bold(true).Render(padLeft(cellTxt, 6)) // High cluster correlation risk
			} else if v <= 0.20 {
				rowStr += " " + s.Positive.Render(padLeft(cellTxt, 6)) // Strong diversifier
			} else {
				rowStr += " " + s.Secondary.Render(padLeft(cellTxt, 6))
			}
		}
		lines = append(lines, rowStr)
	}
	return renderPaneBox(s.PaneBlurred, outerW, outerH, strings.Join(lines, "\n"))
}

func (m *AppModel) renderRiskTailDaysPane(outerW, outerH int) string {
	s := m.styles
	innerW := maxInt(16, outerW-4)
	ra := m.ws.RiskAnalytics
	ccy := m.ws.BaseCurrency

	lines := []string{s.PaneTitleBlur.Render("Empirical Tail Realizations (1Y Book)")}
	if !ra.HasData {
		lines = append(lines, "", s.Muted.Render("Waiting for OHLCV return series..."))
		return renderPaneBox(s.PaneBlurred, outerW, outerH, strings.Join(lines, "\n"))
	}

	bestStr := domain.FormatSignedMoney(decimal.NewFromFloat(ra.BestDayBase), ccy, m.privacy)
	worstStr := domain.FormatSignedMoney(decimal.NewFromFloat(ra.WorstDayBase), ccy, m.privacy)
	lines = append(lines,
		joinLR("Best Session ("+ra.BestDayDate+"):", s.Positive.Bold(true).Render(fmt.Sprintf("%s (%+.2f%%)", bestStr, ra.BestDayPct)), innerW),
		joinLR("Worst Session ("+ra.WorstDayDate+"):", s.Negative.Bold(true).Render(fmt.Sprintf("%s (%+.2f%%)", worstStr, ra.WorstDayPct)), innerW),
		"",
		s.SectionHeader.Render("Worst Historical Drawdown Sessions"),
	)
	for _, wd := range ra.WorstDays {
		amt := domain.FormatSignedMoney(decimal.NewFromFloat(wd.PnLBase), ccy, m.privacy)
		lines = append(lines, joinLR("  "+wd.Date, s.Negative.Render(fmt.Sprintf("%s (%.2f%%)", amt, wd.ReturnPct)), innerW))
	}
	return renderPaneBox(s.PaneBlurred, outerW, outerH, strings.Join(lines, "\n"))
}
