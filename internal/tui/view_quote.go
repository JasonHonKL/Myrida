package tui

import (
	"fmt"
	"strings"

	"github.com/JasonHonKL/Myrida/internal/api"
	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/charmbracelet/lipgloss"
	"github.com/shopspring/decimal"
)

var quoteTimeRanges = []domain.TimeRange{domain.Range1M, domain.Range1Y, domain.Range2Y, domain.Range5Y}

func (m *AppModel) renderQuoteTab(bodyW, bodyH int) string {
	banner := m.renderQuoteBanner(bodyW)
	bannerH := lipgloss.Height(banner)
	remH := maxInt(10, bodyH-bannerH)

	upperH := maxInt(9, remH*58/100)
	lowerH := maxInt(6, remH-upperH)

	if bodyW >= 96 {
		leftW := bodyW * 62 / 100
		rightW := bodyW - leftW

		upper := lipgloss.JoinHorizontal(
			lipgloss.Top,
			m.renderQuoteChartPane(leftW, upperH),
			m.renderQuoteTechMatrixPane(rightW, upperH),
		)
		lower := lipgloss.JoinHorizontal(
			lipgloss.Top,
			m.renderQuoteConsensusPane(leftW, lowerH),
			m.renderQuotePositionPane(rightW, lowerH),
		)
		return lipgloss.JoinVertical(lipgloss.Left, banner, upper, lower)
	}

	return lipgloss.JoinVertical(
		lipgloss.Left,
		banner,
		m.renderQuoteChartPane(bodyW, upperH),
		m.renderQuoteTechMatrixPane(bodyW, lowerH),
	)
}

func (m *AppModel) renderQuoteBanner(outerW int) string {
	s := m.styles
	innerW := maxInt(20, outerW-4)
	sec := m.ws.SecurityDetail

	sym := m.quoteSymbol
	name := sym
	ccy := "USD"
	pxStr := "Syncing..."
	deltaStr := ""
	starStr := ""
	ohlcLine := ""

	if sec != nil {
		sym = sec.Symbol
		name = sec.Name
		if sec.Currency != "" {
			ccy = sec.Currency
		}
		if sec.Watchlisted {
			starStr = s.Warning.Render(" ★")
		}
		if sec.Price > 0 {
			pxStr = domain.FormatMoney(decimal.NewFromFloat(sec.Price), ccy, false)
			st := s.SignedStyle(sec.DayChange >= 0, sec.DayChange < 0)
			deltaStr = st.Bold(true).Render(fmt.Sprintf("%+.2f (%+.2f%% 1D)", sec.DayChange, sec.DayChangePct))
		}
		if sec.High52W > 0 {
			gauge := render52WeekBar(sec.PctIn52W, 14, s)
			rvol := "—"
			if sec.RelativeVol > 0 {
				rvol = fmt.Sprintf("%.2fx", sec.RelativeVol)
			}
			ohlcLine = fmt.Sprintf("O %.2f · H %.2f · L %.2f · RVOL %s   │   52W: %.2f %s %.2f (%.0f%%)",
				sec.Open, sec.High, sec.Low, rvol, sec.Low52W, gauge, sec.High52W, sec.PctIn52W)
		}
	}

	var rangePills []string
	for _, r := range quoteTimeRanges {
		if r == m.quoteRange {
			rangePills = append(rangePills, s.PillActive.Render(string(r)))
		} else {
			rangePills = append(rangePills, s.PillInactive.Render(string(r)))
		}
	}

	modeLabel := "Braille + SMA20"
	switch strings.ToLower(m.quoteChartMode) {
	case "candle":
		modeLabel = "OHLC Candlesticks"
	case "arc":
		modeLabel = "Arc + SMA20"
	}

	row1Left := fmt.Sprintf("%s %s%s   %s  %s",
		s.PillActive.Render(" "+sym+" <DES> "),
		s.Bold.Render(truncateWidth(name, 28)),
		starStr,
		s.CardValue.Render(pxStr),
		deltaStr,
	)
	row1Right := lipgloss.JoinHorizontal(
		lipgloss.Center,
		lipgloss.JoinHorizontal(lipgloss.Center, rangePills...),
		"  ",
		s.BadgeAccent.Render(modeLabel+" [g]"),
	)

	row2Right := s.Muted.Render("[f] Ticker  •  [s] Buy  •  [b] Backtest  •  [!] Alert  •  [w] ★")
	row2Left := s.Secondary.Render(ohlcLine)

	return renderPaneBox(s.PaneBlurred, outerW, 4, joinLR(row1Left, row1Right, innerW)+"\n"+joinLR(row2Left, row2Right, innerW))
}

func render52WeekBar(pct float64, width int, s Styles) string {
	pos := clampInt(int(pct/100.0*float64(width-1)+0.5), 0, maxInt(0, width-1))
	var b strings.Builder
	for i := 0; i < width; i++ {
		if i == pos {
			b.WriteString(s.Accent.Render("●"))
		} else {
			b.WriteString(s.Muted.Render("─"))
		}
	}
	return b.String()
}

func (m *AppModel) renderQuoteChartPane(outerW, outerH int) string {
	s := m.styles
	innerW := maxInt(20, outerW-4)
	innerH := maxInt(5, outerH-2)
	sec := m.ws.SecurityDetail

	var legend string
	if strings.EqualFold(m.quoteChartMode, "candle") {
		legend = lipgloss.JoinHorizontal(
			lipgloss.Center,
			s.PaneTitleFocus.Render(fmt.Sprintf("OHLC Candlestick Chart (%s)   ", m.quoteRange)),
			s.Positive.Bold(true).Render("┃ Bullish"),
			"  ",
			s.Negative.Bold(true).Render("┃ Bearish"),
		)
	} else {
		legend = lipgloss.JoinHorizontal(
			lipgloss.Center,
			s.PaneTitleFocus.Render(fmt.Sprintf("Price & Trend Overlay (%s)   ", m.quoteRange)),
			s.ChartLineUp.Bold(true).Render("━ Close"),
			"  ",
			s.ChartLineBench.Bold(true).Render("─ SMA(20)"),
		)
	}

	hint := s.Muted.Render("[v] Cycle Candle / Braille / Arc   [[/]] Horizon")

	var bars []domain.OHLCVBar
	var sma []float64
	ccy := "USD"
	if sec != nil {
		bars = sec.ChartBars
		sma = sec.ChartSMA20
		if sec.Currency != "" {
			ccy = sec.Currency
		}
	}

	body := renderSecurityPriceChart(innerW, maxInt(3, innerH-1), bars, sma, m.quoteChartMode, ccy, m.ws.Refreshing, s)
	return renderPaneBox(s.PaneFocused, outerW, outerH, joinLR(legend, hint, innerW)+"\n"+body)
}

func (m *AppModel) renderQuoteTechMatrixPane(outerW, outerH int) string {
	s := m.styles
	innerH := maxInt(5, outerH-2)
	sec := m.ws.SecurityDetail
	if sec == nil || !sec.HasData {
		return renderPaneBox(s.PaneBlurred, outerW, outerH, s.PaneTitleBlur.Render("Technical & Quant Matrix")+"\n\n"+s.Muted.Render("Syncing market data..."))
	}

	fmtSigned := func(v float64) string {
		st := s.SignedStyle(v > 0, v < 0)
		return st.Render(fmt.Sprintf("%+.1f%%", v))
	}

	sma50Str := "—"
	if sec.HasSMA50 {
		sma50Str = fmt.Sprintf("$%.2f (%s)", sec.SMA50, fmtSigned(sec.DistSMA50Pct))
	}
	sma200Str := "—"
	if sec.HasSMA200 {
		sma200Str = fmt.Sprintf("$%.2f (%s)", sec.SMA200, fmtSigned(sec.DistSMA200Pct))
	}
	rsiStr := "—"
	if sec.HasRSI {
		tag := "Neutral"
		if sec.RSI14 < 33 {
			tag = "Oversold"
		} else if sec.RSI14 > 72 {
			tag = "Overbought"
		}
		rsiStr = fmt.Sprintf("%.1f (%s)", sec.RSI14, tag)
	}
	macdStr := "—"
	if sec.HasMACD {
		macdStr = fmt.Sprintf("%.2f / Sig %.2f (H %+.2f)", sec.MACD, sec.MACDSignal, sec.MACDHist)
	}
	bbStr := "—"
	if sec.HasBB {
		bbStr = fmt.Sprintf("%%B %.0f%%  [%.1f .. %.1f]", sec.BBPercentB, sec.BBLower, sec.BBUpper)
	}
	r3m := "—"
	if sec.Has3M {
		r3m = fmtSigned(sec.Ret3M)
	}
	r1y := "—"
	if sec.Has1Y {
		r1y = fmtSigned(sec.Ret1Y)
	}

	lines := []string{
		s.PaneTitleBlur.Render("Technical & Risk Regime"),
		s.Accent.Render(sec.TrendRegime),
		"",
		fmt.Sprintf("SMA(20):       $%.2f (%s)", sec.SMA20, fmtSigned(sec.DistSMA20Pct)),
		fmt.Sprintf("SMA(50):       %s", sma50Str),
		fmt.Sprintf("SMA(200):      %s", sma200Str),
		"",
		fmt.Sprintf("RSI(14):       %s", rsiStr),
		fmt.Sprintf("MACD(12,26,9): %s", macdStr),
		fmt.Sprintf("Bollinger 2σ:  %s", bbStr),
		fmt.Sprintf("ATR(14):       $%.2f (%.2f%% daily)", sec.ATR14, sec.ATR14Pct),
		"",
		fmt.Sprintf("Ladder:        5D %s · 1M %s · 3M %s · 1Y %s",
			fmtSigned(sec.Ret5D), fmtSigned(sec.Ret1M), r3m, r1y),
		fmt.Sprintf("1Y Sharpe/Vol: %.2f  /  %.1f%% (MaxDD %.1f%%)", sec.Sharpe1Y, sec.AnnVol1Y, sec.MaxDD1Y),
	}
	_ = innerH
	return renderPaneBox(s.PaneBlurred, outerW, outerH, strings.Join(lines, "\n"))
}

func (m *AppModel) renderQuoteConsensusPane(outerW, outerH int) string {
	s := m.styles
	innerW := maxInt(20, outerW-4)
	innerH := maxInt(4, outerH-2)
	sec := m.ws.SecurityDetail

	verdict := ""
	if sec != nil && sec.ConsensusVerdict != "" {
		verdict = s.AccentAlt.Render(sec.ConsensusVerdict)
	}
	topLine := joinLR(s.PaneTitleBlur.Render("Multi-Strategy Consensus Matrix"), verdict, innerW)

	colHdr := renderRowLine(s.TableHeader, strings.Join([]string{
		padRight("STRATEGY", 24),
		padRight("LIVE SIGNAL", 15),
		padLeft("1Y RET", 9),
		padLeft("SHARPE", 7),
		padLeft("WIN%", 7),
		padLeft("MAX DD", 8),
	}, " "), innerW)

	bodyRows := maxInt(1, innerH-3)
	if sec == nil || len(sec.StrategyMatrix) == 0 {
		return renderPaneBox(s.PaneBlurred, outerW, outerH, topLine+"\n"+colHdr+"\n"+s.Muted.Render("  Waiting for 1Y OHLCV bars..."))
	}

	var lines []string
	for i := 0; i < minInt(bodyRows, len(sec.StrategyMatrix)); i++ {
		row := sec.StrategyMatrix[i]
		sigCell := padRight(truncateWidth(row.LiveSignal, 15), 15)
		switch row.SignalRank {
		case 3:
			sigCell = s.Positive.Bold(true).Render(sigCell)
		case 2:
			sigCell = s.Positive.Render(sigCell)
		case 0:
			sigCell = s.Negative.Render(sigCell)
		default:
			sigCell = s.Muted.Render(sigCell)
		}
		retCell := s.SignedStyle(row.Return1YPct > 0, row.Return1YPct < 0).Render(padLeft(fmt.Sprintf("%+.1f%%", row.Return1YPct), 9))

		lines = append(lines, strings.Join([]string{
			padRight(truncateWidth(row.StrategyName, 24), 24),
			sigCell,
			retCell,
			padLeft(fmt.Sprintf("%.2f", row.Sharpe1Y), 7),
			padLeft(fmt.Sprintf("%.0f%%", row.WinRatePct), 7),
			padLeft(fmt.Sprintf("%.1f%%", row.MaxDDPct), 8),
		}, " "))
	}
	return renderPaneBox(s.PaneBlurred, outerW, outerH, lipgloss.JoinVertical(lipgloss.Left, topLine, colHdr, strings.Join(lines, "\n")))
}

func (m *AppModel) renderQuotePositionPane(outerW, outerH int) string {
	s := m.styles
	innerH := maxInt(4, outerH-2)

	var held *domain.HoldingRow
	for i := range m.ws.GlobalSummary.Holdings {
		if strings.EqualFold(m.ws.GlobalSummary.Holdings[i].Symbol, m.quoteSymbol) {
			held = &m.ws.GlobalSummary.Holdings[i]
			break
		}
	}

	lines := []string{s.PaneTitleBlur.Render("Your Portfolio Exposure"), ""}
	if held != nil {
		plTxt := "—"
		if held.UnrealizedPL != nil {
			plTxt = domain.FormatSignedMoney(*held.UnrealizedPL, m.ws.BaseCurrency, m.privacy)
			if held.UnrealizedPLPct != nil {
				plTxt += " (" + domain.FormatPct(*held.UnrealizedPLPct, true) + ")"
			}
		}
		lines = append(lines,
			fmt.Sprintf("Shares Held:   %s (%s)", s.Bold.Render(domain.FormatShares(held.Shares, m.privacy)), held.AccountName),
			fmt.Sprintf("Market Value:  %s (%s NW)",
				s.Bold.Render(domain.FormatMoney(held.ValueBase, m.ws.BaseCurrency, m.privacy)),
				domain.FormatPct(held.WeightNetWorth, false),
			),
			fmt.Sprintf("Unrealized:    %s", plTxt),
		)
	} else {
		lines = append(lines,
			s.Muted.Render(fmt.Sprintf("You currently hold 0 shares of %s.", m.quoteSymbol)),
		)
	}

	lines = append(lines,
		"",
		s.KeyHint.Render("[s]")+" Add / Record Shares in Portfolio",
		s.KeyHint.Render("[b]")+" Open Full Tearsheet in Quant Lab",
		s.KeyHint.Render("[w]")+" Toggle Watchlist ★",
		s.KeyHint.Render("[!]")+" Arm Price Alert",
	)

	// User-defined price alerts for the active security, newest first.
	var symbolAlerts []api.PriceAlert
	for _, alert := range m.ws.PriceAlerts {
		if strings.EqualFold(alert.Symbol, m.quoteSymbol) {
			symbolAlerts = append(symbolAlerts, alert)
		}
	}
	lines = append(lines, "", s.PaneTitleBlur.Render("Price Alerts"))
	if len(symbolAlerts) == 0 {
		lines = append(lines, s.Muted.Render("No alerts · [!] set a level"))
	} else {
		shown := 0
		for _, alert := range symbolAlerts {
			if shown >= 2 {
				break
			}
			cond := "above"
			if alert.Condition == domain.AlertBelow {
				cond = "below"
			}
			target := domain.FormatMoney(alert.Target, m.ws.BaseCurrency, m.privacy)
			if alert.Status == domain.AlertTriggered {
				detail := "FIRED"
				if alert.TriggeredPrice != nil {
					detail = "FIRED @ " + domain.FormatMoney(*alert.TriggeredPrice, m.ws.BaseCurrency, m.privacy)
				}
				lines = append(lines, s.Negative.Render("● "+detail)+s.Muted.Render(" · "+cond+" "+target))
			} else {
				lines = append(lines, s.Positive.Render("○ ARMED")+s.Muted.Render(" · "+cond+" "+target))
			}
			shown++
		}
		if len(symbolAlerts) > shown {
			lines = append(lines, s.Muted.Render(fmt.Sprintf("+%d more alert(s) in the web Alert ticket", len(symbolAlerts)-shown)))
		}
	}
	_ = innerH
	return renderPaneBox(s.PaneBlurred, outerW, outerH, strings.Join(lines, "\n"))
}
