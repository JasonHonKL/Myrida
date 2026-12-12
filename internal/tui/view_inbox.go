package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/charmbracelet/lipgloss"
	"github.com/shopspring/decimal"
)

var mailFolders = []string{"TOP", "INBOX", "ALERTS", "BRIEFS", "SENT"}

type deskMailItem struct {
	ID         string
	Folder     string
	From       string
	Role       string
	Subject    string
	Preview    string
	Priority   string // "HIGH" | "NORMAL"
	Timestamp  time.Time
	Body       []string
	Tags       []string
	ActionTab  int
	ActionSym  string
	ActionDesc string
}

func (m *AppModel) buildDeskMailItems() []deskMailItem {
	sum := m.ws.GlobalSummary
	rk := m.ws.PortfolioRisk
	ra := m.ws.RiskAnalytics
	ccy := m.ws.BaseCurrency
	if ccy == "" {
		ccy = "USD"
	}
	now := time.Now()

	var buys, longs []string
	var firstBuySym string
	for _, r := range m.ws.ScreenerRows {
		if r.SignalRank == 3 {
			if firstBuySym == "" {
				firstBuySym = r.Symbol
			}
			if len(buys) < 5 {
				buys = append(buys, fmt.Sprintf("%s (%d)", r.Symbol, r.QuantScore))
			}
		}
		if r.SignalRank >= 2 && len(longs) < 6 {
			longs = append(longs, r.Symbol)
		}
	}

	stratName := "Active DSL"
	if st, ok := m.activeStrategy(); ok {
		stratName = st.Name
	}

	highRisk := rk.Top3ConcentrationPct >= 45 || rk.VaR95DailyPct >= 2.0 || strings.Contains(rk.RiskRegime, "AGGRESSIVE")
	riskSubj := "RISK MONITOR — Book inside institutional VaR & concentration bands"
	riskPrio := "NORMAL"
	if highRisk {
		riskSubj = fmt.Sprintf("RISK ALERT — VaR %.2f%% · Top-3 Concentration %.1f%% (%s)", rk.VaR95DailyPct, rk.Top3ConcentrationPct, rk.RiskRegime)
		riskPrio = "HIGH"
	}

	var topNewsTitle string
	var topNewsLines []string
	for i, n := range m.newsItems {
		if i == 0 {
			topNewsTitle = n.Title
		}
		if i < 4 {
			topNewsLines = append(topNewsLines, fmt.Sprintf("• [%s] %s", n.Source, n.Title))
		}
	}
	if topNewsTitle == "" {
		topNewsTitle = "Live market tape & quant signal wire active"
		topNewsLines = []string{"• Press [6] to open Bloomberg <TOP> Market Wire or [r] to pull latest RSS dispatches."}
	}

	var factorNote string
	if ra.FactorPnL.HasData {
		factorNote = fmt.Sprintf("Factor Attribution today: Explained %+.2f%% (%s) · Idiosyncratic Alpha Residual %+.2f%% (%s).",
			ra.FactorPnL.ExplainedPct,
			domain.FormatSignedMoney(decimal.NewFromFloat(ra.FactorPnL.ExplainedBase), ccy, m.privacy),
			ra.FactorPnL.ResidualPct,
			domain.FormatSignedMoney(decimal.NewFromFloat(ra.FactorPnL.ResidualBase), ccy, m.privacy),
		)
	} else {
		factorNote = "Multi-factor covariance attribution warms automatically once holdings have 20+ daily OHLCV bars."
	}

	items := []deskMailItem{
		{
			ID:        "morning-command-brief",
			Folder:    "BRIEFS",
			From:      "Desk Strategy",
			Role:      "Morning Portfolio Command",
			Subject:   fmt.Sprintf("MORNING BRIEF — %s Book (%s Today)", domain.FormatMoney(sum.TotalNetWorth, ccy, m.privacy), domain.FormatPct(sum.DayChangePct, true)),
			Preview:   fmt.Sprintf("%d positions across %d accounts · Regime: %s", len(sum.Holdings), len(m.ws.Accounts), rk.RiskRegime),
			Priority:  "HIGH",
			Timestamp: now.Add(-4 * time.Minute),
			Body: []string{
				fmt.Sprintf("Total Net Worth is marked at %s with %s in liquid cash (%s reserve). Day P&L stands at %s (%s).",
					domain.FormatMoney(sum.TotalNetWorth, ccy, m.privacy),
					domain.FormatMoney(sum.TotalCash, ccy, m.privacy),
					domain.FormatPct(sum.CashPct, false),
					domain.FormatSignedMoney(sum.DayChangeBase, ccy, m.privacy),
					domain.FormatPct(sum.DayChangePct, true),
				),
				fmt.Sprintf("95%% 1-Day VaR is %s (-%.2f%%) with CVaR / Expected Shortfall at %s (-%.2f%%). SPY Beta is %.2f.",
					domain.FormatMoney(decimal.NewFromFloat(rk.VaR95DailyBase), ccy, m.privacy),
					rk.VaR95DailyPct,
					domain.FormatMoney(decimal.NewFromFloat(rk.CVaR95DailyBase), ccy, m.privacy),
					rk.CVaR95DailyPct,
					rk.BetaSPY,
				),
				factorNote,
			},
			Tags:       []string{"TOP", "BRIEF", "BOOK"},
			ActionTab:  tabOverview,
			ActionDesc: "Jump to 1 Overview",
		},
		{
			ID:        "risk-cockpit-alert",
			Folder:    "ALERTS",
			From:      "Institutional Risk Desk",
			Role:      "Ex-Ante Covariance & Tail Risk",
			Subject:   riskSubj,
			Preview:   fmt.Sprintf("Ex-Ante Vol %.1f%% · Tracking Err %.1f%% · Eff. Positions %.1f", ra.ExAnteVolPct, ra.TrackingErrorPct, rk.EffectivePositions),
			Priority:  riskPrio,
			Timestamp: now.Add(-14 * time.Minute),
			Body: []string{
				fmt.Sprintf("Ex-Ante Covariance Volatility is %.2f%% annualized with %.2f%% tracking error vs SPY.", ra.ExAnteVolPct, ra.TrackingErrorPct),
				fmt.Sprintf("Top-3 Concentration is %.1f%% across %.1f effective HHI positions (average pairwise correlation %.2f).",
					rk.Top3ConcentrationPct, rk.EffectivePositions, rk.AvgPairwiseCorr),
				"Press [Enter] to inspect Marginal Risk Contributions, Multi-Factor Betas, Stress Scenarios, and the Correlation Matrix in [8] Risk Cockpit.",
			},
			Tags:       []string{"RISK", "COVARIANCE", "VAR"},
			ActionTab:  tabRisk,
			ActionDesc: "Open 8 Risk Cockpit",
		},
		{
			ID:        "quant-signal-dispatch",
			Folder:    "ALERTS",
			From:      "Quant Alpha Scanner",
			Role:      "Cross-Sectional Signal Desk",
			Subject:   fmt.Sprintf("ALPHA SCAN — %d Fresh BUY Triggers · %d Active Long Trends (%s)", len(buys), len(longs), stratName),
			Preview:   strings.Join(buys, " · "),
			Priority:  "HIGH",
			Timestamp: now.Add(-25 * time.Minute),
			Body: []string{
				fmt.Sprintf("Strategy %q evaluated %d universe instruments.", stratName, len(m.ws.ScreenerRows)),
				func() string {
					if len(buys) > 0 {
						return "Fresh BUY entry signals today: " + strings.Join(buys, ", ") + "."
					}
					return "No new bar-0 entry triggers today; existing trend positions remain active: " + strings.Join(longs, ", ") + "."
				}(),
				"Press [Enter] to open [3] Discover Screener or [4] Quant Lab to run the 5x5 Parameter Sweep & Cross-Sectional IC analysis.",
			},
			Tags:       []string{"ALPHA", "SIGNAL", "DSL"},
			ActionTab:  tabDiscover,
			ActionSym:  firstBuySym,
			ActionDesc: "Open 3 Discover Screener",
		},
		{
			ID:        "book-accounting-memo",
			Folder:    "INBOX",
			From:      "Prime Brokerage & OMS",
			Role:      "Book, Cash & Execution Blotter",
			Subject:   fmt.Sprintf("OMS BLOTTER — %d Paper Orders · %d Ledger Entries · %d Live Accounts", len(m.paperOrders), len(m.paperLedger), len(m.ws.Accounts)),
			Preview:   "Audit paper fills, open limit orders, cash dividends & realized P&L.",
			Priority:  "NORMAL",
			Timestamp: now.Add(-39 * time.Minute),
			Body: []string{
				fmt.Sprintf("Your book holds %d equity/ETF positions across %d accounts with %s cash.",
					len(sum.Holdings), len(m.ws.Accounts), domain.FormatMoney(sum.TotalCash, ccy, m.privacy)),
				"Use [9] Blotter <OMS> to stage Market/Limit BUY, SELL, SHORT, or COVER tickets, simulate fills, or credit per-share cash dividends.",
			},
			Tags:       []string{"OMS", "LEDGER"},
			ActionTab:  tabBlotter,
			ActionDesc: "Open 9 Paper OMS Blotter",
		},
		{
			ID:        "top-wire-digest",
			Folder:    "BRIEFS",
			From:      "Bloomberg <TOP> Wire Desk",
			Role:      "Global Macro & Equity News",
			Subject:   "WIRE DIGEST — " + truncateWidth(topNewsTitle, 64),
			Preview:   fmt.Sprintf("%d curated headlines cached", len(m.newsItems)),
			Priority:  "NORMAL",
			Timestamp: now.Add(-52 * time.Minute),
			Body:      append([]string{"Top headlines from the market desk:"}, topNewsLines...),
			Tags:       []string{"WIRE", "TOP"},
			ActionTab:  tabNews,
			ActionDesc: "Open 6 News <TOP>",
		},
	}

	items = append(items, m.sentMails...)

	folder := mailFolders[clampInt(m.mailFolderIdx, 0, len(mailFolders)-1)]
	if folder == "TOP" {
		var top []deskMailItem
		for _, it := range items {
			if it.Folder != "SENT" {
				top = append(top, it)
			}
		}
		return top
	}
	var filtered []deskMailItem
	for _, it := range items {
		if it.Folder == folder {
			filtered = append(filtered, it)
		}
	}
	return filtered
}

func (m *AppModel) renderInboxTab(bodyW, bodyH int) string {
	items := m.buildDeskMailItems()
	m.mailCursor = clampInt(m.mailCursor, 0, maxInt(0, len(items)-1))

	hdr := m.renderMailHeaderBar(bodyW, items)
	hdrH := lipgloss.Height(hdr)
	remH := maxInt(8, bodyH-hdrH)

	if bodyW >= 96 {
		leftW := bodyW * 48 / 100
		rightW := bodyW - leftW
		return lipgloss.JoinVertical(
			lipgloss.Left,
			hdr,
			lipgloss.JoinHorizontal(
				lipgloss.Top,
				m.renderMailListPane(leftW, remH, items),
				m.renderMailReaderPane(rightW, remH, items),
			),
		)
	}
	topH := maxInt(6, remH*50/100)
	botH := maxInt(6, remH-topH)
	return lipgloss.JoinVertical(
		lipgloss.Left,
		hdr,
		m.renderMailListPane(bodyW, topH, items),
		m.renderMailReaderPane(bodyW, botH, items),
	)
}

func (m *AppModel) renderMailHeaderBar(outerW int, items []deskMailItem) string {
	s := m.styles
	innerW := maxInt(20, outerW-4)

	var pills []string
	for i, f := range mailFolders {
		if i == m.mailFolderIdx {
			pills = append(pills, s.PillActive.Render(f))
		} else {
			pills = append(pills, s.PillInactive.Render(f))
		}
	}

	unread := 0
	for _, it := range items {
		if !m.mailRead[it.ID] {
			unread++
		}
	}
	badge := s.BadgeLive.Render("ALL READ")
	if unread > 0 {
		badge = s.BadgeWarn.Render(fmt.Sprintf("● %d UNREAD", unread))
	}

	left := lipgloss.JoinHorizontal(lipgloss.Center, s.PaneTitleFocus.Render("MSG "), lipgloss.JoinHorizontal(lipgloss.Center, pills...), "  ", badge)
	right := s.Muted.Render("[h/l] Folder  •  [n] Compose Desk Note  •  [Enter] Open Action")
	return renderPaneBox(s.PaneBlurred, outerW, 3, joinLR(left, right, innerW))
}

func (m *AppModel) renderMailListPane(outerW, outerH int, items []deskMailItem) string {
	s := m.styles
	innerW := maxInt(20, outerW-4)
	innerH := maxInt(4, outerH-2)

	topLine := joinLR(
		s.PaneTitleFocus.Render("Bloomberg <MSG> Desk Mail"),
		s.Muted.Render(fmt.Sprintf("%d dispatches", len(items))),
		innerW,
	)
	colHdr := renderRowLine(s.TableHeader, strings.Join([]string{
		padRight("   AGE", 7),
		padRight("FROM", 16),
		padRight("SUBJECT", maxInt(14, innerW-26)),
	}, " "), innerW)

	bodyRows := maxInt(1, innerH-3)
	if len(items) == 0 {
		return renderPaneBox(s.PaneFocused, outerW, outerH, topLine+"\n"+colHdr+"\n\n  "+s.Muted.Render("No messages in this folder — press [n] to compose a desk memo."))
	}

	if m.mailCursor < m.mailScroll {
		m.mailScroll = m.mailCursor
	} else if m.mailCursor >= m.mailScroll+bodyRows {
		m.mailScroll = m.mailCursor - bodyRows + 1
	}
	m.mailScroll = clampInt(m.mailScroll, 0, maxInt(0, len(items)-bodyRows))

	subjW := maxInt(14, innerW-26)
	lines := []string{topLine, colHdr}
	end := minInt(len(items), m.mailScroll+bodyRows)
	for i := m.mailScroll; i < end; i++ {
		it := items[i]
		sel := i == m.mailCursor
		dot := "•"
		if m.mailRead[it.ID] {
			dot = " "
		}
		if it.Priority == "HIGH" && !m.mailRead[it.ID] {
			dot = "!"
		}
		prefix := " " + dot + " "
		if sel {
			prefix = "▸" + dot + " "
		}
		row := strings.Join([]string{
			padRight(prefix+formatRelTime(it.Timestamp), 7),
			padRight(truncateWidth(it.From, 16), 16),
			padRight(truncateWidth(it.Subject, subjW), subjW),
		}, " ")
		if sel {
			lines = append(lines, renderRowLine(s.RowCursor, row, innerW))
		} else if !m.mailRead[it.ID] {
			lines = append(lines, s.Bold.Render(row))
		} else {
			lines = append(lines, s.Secondary.Render(row))
		}
	}
	return renderPaneBox(s.PaneFocused, outerW, outerH, strings.Join(lines, "\n"))
}

func (m *AppModel) renderMailReaderPane(outerW, outerH int, items []deskMailItem) string {
	s := m.styles
	innerW := maxInt(18, outerW-4)
	if len(items) == 0 || m.mailCursor >= len(items) {
		return renderPaneBox(s.PaneBlurred, outerW, outerH, s.PaneTitleBlur.Render("Message Reader")+"\n\n"+s.Muted.Render("Select a dispatch."))
	}
	it := items[m.mailCursor]

	prioBadge := s.Badge.Render(it.Folder)
	if it.Priority == "HIGH" {
		prioBadge = s.ChipBuy.Render(" PRIORITY · " + it.Folder + " ")
	}

	var lines []string
	lines = append(lines,
		joinLR(s.Bold.Render(it.From+" ("+it.Role+")"), prioBadge, innerW),
		s.Muted.Render(it.Timestamp.Local().Format("Mon Jan 02 15:04:05")),
		"",
	)
	for _, sl := range wrapPlainText(it.Subject, innerW) {
		lines = append(lines, s.Accent.Render(sl))
	}
	lines = append(lines, "")

	for _, para := range it.Body {
		for _, wl := range wrapPlainText(para, innerW) {
			lines = append(lines, s.RowNormal.Render(wl))
		}
		lines = append(lines, "")
	}

	if len(it.Tags) > 0 {
		var chips []string
		for _, tg := range it.Tags {
			chips = append(chips, s.PillInactive.Render("#"+tg))
		}
		lines = append(lines, strings.Join(chips, " "))
	}

	if it.ActionDesc != "" {
		lines = append(lines, "", s.KeyHint.Render("[Enter]")+" "+it.ActionDesc+"   "+s.KeyHint.Render("[n]")+" Compose Memo")
	}

	return renderPaneBox(s.PaneBlurred, outerW, outerH, strings.Join(lines, "\n"))
}
