package tui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/JasonHonKL/Myrida/internal/api"
	"github.com/charmbracelet/lipgloss"
)

var newsFilterTabs = []string{"TOP", "ALL WIRE", "MY BOOK", "TECH & AI", "MACRO & FED"}

var newsTechKeywords = []string{
	"tech", "ai ", "chip", "semiconductor", "nvidia", "apple", "microsoft",
	"tesla", "meta", "amazon", "google", "alphabet", "software", "cloud", "data center",
}

var newsMacroKeywords = []string{
	"fed", "rate", "inflation", "treasury", "yield", "dollar", "oil", "gold",
	"bitcoin", "tariff", "jobs", "cpi", "gdp", "recession", "central bank", "bond",
}

var newsTier1Sources = []string{
	"reuters", "bloomberg", "wsj", "wall street journal", "financial times",
	"ft.com", "cnbc", "marketwatch", "associated press", "barron",
}

func (m *AppModel) filteredNewsItems() []api.NewsItem {
	src := m.newsItems
	if len(src) == 0 {
		src = m.synthesizeDeskWireFallback()
	}

	myTickers := make(map[string]bool)
	for _, h := range m.ws.GlobalSummary.Holdings {
		myTickers[strings.ToUpper(h.Symbol)] = true
	}
	for sym := range m.ws.Watchlist {
		myTickers[strings.ToUpper(sym)] = true
	}

	tab := newsFilterTabs[clampInt(m.newsTabIdx, 0, len(newsFilterTabs)-1)]
	var out []api.NewsItem
	for _, it := range src {
		hay := strings.ToLower(it.Title + " " + it.Summary)
		switch tab {
		case "MY BOOK":
			hit := false
			for _, tk := range it.Tickers {
				if myTickers[strings.ToUpper(tk)] {
					hit = true
					break
				}
			}
			if !hit {
				for tk := range myTickers {
					if strings.Contains(strings.ToUpper(it.Title), tk) {
						hit = true
						break
					}
				}
			}
			if !hit {
				continue
			}
		case "TECH & AI":
			if !containsAnyKeyword(hay, newsTechKeywords) {
				continue
			}
		case "MACRO & FED":
			if !containsAnyKeyword(hay, newsMacroKeywords) {
				continue
			}
		}
		out = append(out, it)
	}

	if tab == "TOP" {
		sort.SliceStable(out, func(i, j int) bool {
			qi, qj := scoreNewsQuality(out[i]), scoreNewsQuality(out[j])
			if qi != qj {
				return qi > qj
			}
			return out[i].PublishedAt.After(out[j].PublishedAt)
		})
	}
	return out
}

func scoreNewsQuality(it api.NewsItem) int {
	src := strings.ToLower(it.Source)
	score := 10
	for _, s := range newsTier1Sources {
		if strings.Contains(src, s) {
			score += 30
			break
		}
	}
	ageHrs := time.Since(it.PublishedAt).Hours()
	switch {
	case ageHrs < 2:
		score += 16
	case ageHrs < 6:
		score += 10
	case ageHrs < 24:
		score += 4
	}
	if len(it.Tickers) > 0 {
		score += 5
	}
	return score
}

func containsAnyKeyword(haystack string, words []string) bool {
	for _, w := range words {
		if strings.Contains(haystack, w) {
			return true
		}
	}
	return false
}

// synthesizeDeskWireFallback produces live internal market dispatches when offline or before RSS returns.
func (m *AppModel) synthesizeDeskWireFallback() []api.NewsItem {
	now := time.Now().UTC()
	var out []api.NewsItem

	for i, tp := range m.ws.MarketTape {
		if !tp.HasQuote {
			continue
		}
		dir := "advances"
		if tp.DayChangePct < 0 {
			dir = "retreats"
		}
		out = append(out, api.NewsItem{
			ID:          fmt.Sprintf("desk-tape-%s", tp.Symbol),
			Title:       fmt.Sprintf("%s (%s) %s %+.2f%% to %.2f in active benchmark session", tp.Label, tp.Symbol, dir, tp.DayChangePct, tp.Price),
			Source:      "Myrida Market Desk",
			PublishedAt: now.Add(-time.Duration(i*7+2) * time.Minute),
			Summary:     fmt.Sprintf("Live desk tape tracking %s at %.2f (%+.2f%% 1D). Press [Enter] or [i] to inspect OHLC candlesticks and multi-strategy consensus in <DES>.", tp.Symbol, tp.Price, tp.DayChangePct),
			Tickers:     []string{tp.Symbol},
		})
	}

	for i, r := range m.ws.ScreenerRows {
		if i >= 6 || !r.HasData {
			break
		}
		out = append(out, api.NewsItem{
			ID:          fmt.Sprintf("desk-sig-%s", r.Symbol),
			Title:       fmt.Sprintf("Quant Scanner: %s scores %d/99 (%s) — %s", r.Symbol, r.QuantScore, r.Verdict, r.StrategySignal),
			Source:      "Quant Signal Wire",
			PublishedAt: now.Add(-time.Duration(i*11+5) * time.Minute),
			Summary:     strings.Join(r.Reasons, " • "),
			Tickers:     []string{r.Symbol},
		})
	}
	return out
}

func (m *AppModel) renderNewsTab(bodyW, bodyH int) string {
	items := m.filteredNewsItems()
	m.newsCursor = clampInt(m.newsCursor, 0, maxInt(0, len(items)-1))

	hdr := m.renderNewsHeaderBar(bodyW, len(items))
	hdrH := lipgloss.Height(hdr)
	remH := maxInt(8, bodyH-hdrH)

	if bodyW >= 96 {
		leftW := bodyW * 58 / 100
		rightW := bodyW - leftW
		return lipgloss.JoinVertical(
			lipgloss.Left,
			hdr,
			lipgloss.JoinHorizontal(
				lipgloss.Top,
				m.renderNewsListPane(leftW, remH, items),
				m.renderNewsReaderPane(rightW, remH, items),
			),
		)
	}
	topH := maxInt(6, remH*58/100)
	botH := maxInt(5, remH-topH)
	return lipgloss.JoinVertical(
		lipgloss.Left,
		hdr,
		m.renderNewsListPane(bodyW, topH, items),
		m.renderNewsReaderPane(bodyW, botH, items),
	)
}

func (m *AppModel) renderNewsHeaderBar(outerW, count int) string {
	s := m.styles
	innerW := maxInt(20, outerW-4)

	var pills []string
	for i, label := range newsFilterTabs {
		if i == m.newsTabIdx {
			pills = append(pills, s.PillActive.Render(label))
		} else {
			pills = append(pills, s.PillInactive.Render(label))
		}
	}

	wireBadge := s.BadgeLive.Render("● WIRE LIVE")
	if m.newsLoading {
		wireBadge = s.BadgeWarn.Render("↻ PULLING RSS WIRE...")
	} else if len(m.newsItems) == 0 {
		wireBadge = s.BadgeWarn.Render("○ DESK WIRE (OFFLINE/WARMING)")
	}

	left := lipgloss.JoinHorizontal(lipgloss.Center, s.PaneTitleFocus.Render("TOP "), lipgloss.JoinHorizontal(lipgloss.Center, pills...), "  ", wireBadge)
	right := s.Muted.Render(fmt.Sprintf("%d stories  •  [h/l] Filter  •  [r] Pull Wire  •  [i/Enter] <DES>", count))
	return renderPaneBox(s.PaneBlurred, outerW, 3, joinLR(left, right, innerW))
}

func (m *AppModel) renderNewsListPane(outerW, outerH int, items []api.NewsItem) string {
	s := m.styles
	innerW := maxInt(20, outerW-4)
	innerH := maxInt(4, outerH-2)

	topLine := joinLR(
		s.PaneTitleFocus.Render("Bloomberg <TOP> Ranked Wire"),
		s.Muted.Render("CNBC · MarketWatch · Google News"),
		innerW,
	)
	colHdr := renderRowLine(s.TableHeader, strings.Join([]string{
		padRight("  AGE", 7),
		padRight("SOURCE", 14),
		padRight("HEADLINE", maxInt(16, innerW-34)),
		padRight("TICKER", 8),
	}, " "), innerW)

	bodyRows := maxInt(1, innerH-3)
	if len(items) == 0 {
		msg := s.Muted.Render("No stories match this filter — press [h/l] to switch wire desks or [r] to pull RSS.")
		return renderPaneBox(s.PaneFocused, outerW, outerH, topLine+"\n"+colHdr+"\n\n  "+msg)
	}

	if m.newsCursor < m.newsScroll {
		m.newsScroll = m.newsCursor
	} else if m.newsCursor >= m.newsScroll+bodyRows {
		m.newsScroll = m.newsCursor - bodyRows + 1
	}
	m.newsScroll = clampInt(m.newsScroll, 0, maxInt(0, len(items)-bodyRows))

	headW := maxInt(16, innerW-34)
	var lines []string
	lines = append(lines, topLine, colHdr)

	end := minInt(len(items), m.newsScroll+bodyRows)
	for i := m.newsScroll; i < end; i++ {
		it := items[i]
		sel := i == m.newsCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		age := padRight(prefix+formatRelTime(it.PublishedAt), 7)
		src := padRight(truncateWidth(it.Source, 14), 14)
		title := padRight(truncateWidth(it.Title, headW), headW)
		tkr := "—"
		if len(it.Tickers) > 0 {
			tkr = it.Tickers[0]
		}
		tkrCol := padRight(truncateWidth(tkr, 8), 8)
		if !sel && tkr != "—" {
			tkrCol = s.Accent.Render(tkrCol)
		}

		row := strings.Join([]string{age, src, title, tkrCol}, " ")
		if sel {
			lines = append(lines, renderRowLine(s.RowCursor, row, innerW))
		} else {
			lines = append(lines, row)
		}
	}

	return renderPaneBox(s.PaneFocused, outerW, outerH, strings.Join(lines, "\n"))
}

func (m *AppModel) renderNewsReaderPane(outerW, outerH int, items []api.NewsItem) string {
	s := m.styles
	innerW := maxInt(18, outerW-4)
	if len(items) == 0 || m.newsCursor >= len(items) {
		return renderPaneBox(s.PaneBlurred, outerW, outerH, s.PaneTitleBlur.Render("Story Terminal")+"\n\n"+s.Muted.Render("Select a headline on the left."))
	}

	it := items[m.newsCursor]
	tsStr := "Live Wire"
	if !it.PublishedAt.IsZero() {
		tsStr = it.PublishedAt.Local().Format("Jan 02 15:04") + " (" + formatRelTime(it.PublishedAt) + " ago)"
	}

	var lines []string
	lines = append(lines,
		joinLR(s.PaneTitleBlur.Render("Wire Story Reader"), s.BadgeAccent.Render(it.Source), innerW),
		s.Muted.Render(tsStr),
		"",
	)

	for _, tl := range wrapPlainText(it.Title, innerW) {
		lines = append(lines, s.Bold.Render(tl))
	}
	lines = append(lines, "")

	summary := strings.TrimSpace(it.Summary)
	if summary == "" {
		summary = "Full wire headline dispatch from " + it.Source + "."
	}
	for _, sl := range wrapPlainText(summary, innerW) {
		lines = append(lines, s.Secondary.Render(sl))
	}

	primaryTicker := m.extractNewsPrimaryTicker(it)
	if len(it.Tickers) > 0 || primaryTicker != "" {
		var chips []string
		for _, tk := range it.Tickers {
			chips = append(chips, s.PillActive.Render(tk))
		}
		if len(chips) == 0 && primaryTicker != "" {
			chips = append(chips, s.PillActive.Render(primaryTicker))
		}
		lines = append(lines, "", s.SectionHeader.Render("Linked Securities"), strings.Join(chips, "  "))
	}

	if it.Link != "" {
		lines = append(lines, "", s.Muted.Render("URL: "+truncateWidth(it.Link, maxInt(10, innerW-5))))
	}

	if primaryTicker != "" {
		lines = append(lines,
			"",
			s.KeyHint.Render("[Enter/i]")+fmt.Sprintf(" Open %s <DES>   ", primaryTicker)+s.KeyHint.Render("[b]")+fmt.Sprintf(" Backtest %s", primaryTicker),
			s.KeyHint.Render("[s]")+fmt.Sprintf(" Record %s Trade   ", primaryTicker)+s.KeyHint.Render("[w]")+" Watchlist ★",
		)
	}

	return renderPaneBox(s.PaneBlurred, outerW, outerH, strings.Join(lines, "\n"))
}

func (m *AppModel) extractNewsPrimaryTicker(it api.NewsItem) string {
	if len(it.Tickers) > 0 && it.Tickers[0] != "" {
		return strings.ToUpper(it.Tickers[0])
	}
	upper := strings.ToUpper(it.Title)
	for _, h := range m.ws.GlobalSummary.Holdings {
		if strings.Contains(upper, strings.ToUpper(h.Symbol)) {
			return strings.ToUpper(h.Symbol)
		}
	}
	for _, r := range m.ws.ScreenerRows {
		if len(r.Symbol) >= 3 && strings.Contains(upper, strings.ToUpper(r.Symbol)) {
			return strings.ToUpper(r.Symbol)
		}
	}
	return m.quoteSymbol
}
