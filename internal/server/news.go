package server

import (
	"context"
	"encoding/xml"
	"fmt"
	"hash/fnv"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/JasonHonKL/Myrida/internal/api"
	"github.com/JasonHonKL/Myrida/internal/domain"
)

const (
	newsCacheTTL      = 2 * time.Minute
	maxNewsSymbols    = 8
	defaultNewsSource = "CNBC · MarketWatch · Google News"
)

var (
	htmlTagRE    = regexp.MustCompile(`(?s)<[^>]*>`)
	optionCodeRE = regexp.MustCompile(`(?i)\([a-z0-9]{5,}[cp]\d{5,}\)`)
	autoGenRE    = regexp.MustCompile(`(?i)(stock|shares?) (falls|sinks|dips|gains|rises|climbs|outpaces|outpaced|laps|slides|jumps) (as|amid|while|the)`)
	spaceRunRE   = regexp.MustCompile(`\s+`)
	newsDateForm = []string{
		time.RFC1123Z,
		time.RFC1123,
		time.RFC822Z,
		time.RFC822,
		time.RFC3339,
		"Mon, 2 Jan 2006 15:04:05 -0700",
		"Mon, 2 Jan 2006 15:04:05 MST",
	}
)

type newsCacheEntry struct {
	items     []api.NewsItem
	fetchedAt time.Time
}

type rssDocument struct {
	Channel struct {
		Title string    `xml:"title"`
		Items []rssItem `xml:"item"`
	} `xml:"channel"`
}

type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
	PubDate     string `xml:"pubDate"`
	Source      struct {
		Name string `xml:",chardata"`
	} `xml:"source"`
}

// handleNews aggregates general-market and per-ticker RSS headlines into a single
// cached, deduplicated wire feed for the web terminal.
func (s *Server) handleNews(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	symbols := normalizeNewsSymbols(r.URL.Query().Get("symbols"))
	limit := 48
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 && v <= 120 {
			limit = v
		}
	}

	key := q + "|" + strings.Join(symbols, ",")
	s.newsMu.Lock()
	if entry, ok := s.newsCache[key]; ok && time.Since(entry.fetchedAt) < newsCacheTTL {
		items := append([]api.NewsItem(nil), entry.items...)
		fetchedAt := entry.fetchedAt
		s.newsMu.Unlock()
		writeJSON(w, http.StatusOK, api.NewsResponse{
			Items:     trimNews(items, limit),
			FetchedAt: fetchedAt,
			Source:    defaultNewsSource,
			Cached:    true,
		})
		return
	}
	s.newsMu.Unlock()

	items, err := s.fetchNews(r.Context(), q, symbols)
	if err != nil && len(items) == 0 {
		writeErr(w, http.StatusBadGateway, fmt.Errorf("news wire unavailable: %w", err))
		return
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].PublishedAt.After(items[j].PublishedAt)
	})
	items = dedupeNews(items)
	fetchedAt := time.Now().UTC()

	s.newsMu.Lock()
	if s.newsCache == nil {
		s.newsCache = make(map[string]newsCacheEntry)
	}
	s.newsCache[key] = newsCacheEntry{items: items, fetchedAt: fetchedAt}
	s.newsMu.Unlock()

	writeJSON(w, http.StatusOK, api.NewsResponse{
		Items:     trimNews(items, limit),
		FetchedAt: fetchedAt,
		Source:    defaultNewsSource,
		Cached:    false,
	})
}

type newsFeedSpec struct {
	URL     string
	Source  string
	Tickers []string
	Limit   int
}

func (s *Server) fetchNews(ctx context.Context, query string, symbols []string) ([]api.NewsItem, error) {
	type result struct {
		items []api.NewsItem
		err   error
	}

	feeds := make([]newsFeedSpec, 0, len(symbols)+6)
	if query != "" {
		feeds = append(feeds, newsFeedSpec{
			URL:   googleNewsFeed(query + " when:2d"),
			Limit: 40,
		})
	} else {
		// Reputable market desks first; Google News supplies ticker-specific
		// relevance where a desk feed does not exist.
		feeds = append(feeds,
			newsFeedSpec{URL: "https://www.cnbc.com/id/10000664/device/rss/rss.html", Source: "CNBC", Limit: 14},
			newsFeedSpec{URL: "https://www.cnbc.com/id/20910258/device/rss/rss.html", Source: "CNBC", Limit: 12},
			newsFeedSpec{URL: "https://www.cnbc.com/id/15839135/device/rss/rss.html", Source: "CNBC", Limit: 12},
			newsFeedSpec{URL: "https://www.cnbc.com/id/19854910/device/rss/rss.html", Source: "CNBC", Limit: 12},
			newsFeedSpec{URL: "https://feeds.content.dowjones.io/public/rss/mw_marketpulse", Source: "MarketWatch", Limit: 14},
		)
	}

	for _, sym := range symbols {
		query := fmt.Sprintf("\"%s\" stock when:2d", sym)
		if name := shortCompanyName(symbolCompanyName(sym)); name != "" {
			query = fmt.Sprintf("(\"%s\" OR \"%s\") stock when:2d", sym, name)
		}
		feeds = append(feeds, newsFeedSpec{
			URL:     googleNewsFeed(query),
			Tickers: []string{sym},
			Limit:   10,
		})
	}

	results := make([]result, len(feeds))
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i, feed := range feeds {
		wg.Add(1)
		go func(idx int, spec newsFeedSpec) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				results[idx] = result{err: ctx.Err()}
				return
			}
			items, err := s.fetchRSS(ctx, spec)
			results[idx] = result{items: items, err: err}
		}(i, feed)
	}
	wg.Wait()

	var all []api.NewsItem
	var firstErr error
	for _, res := range results {
		if res.err != nil && firstErr == nil {
			firstErr = res.err
		}
		all = append(all, res.items...)
	}
	if len(all) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return all, firstErr
}

func (s *Server) fetchRSS(ctx context.Context, spec newsFeedSpec) ([]api.NewsItem, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, spec.URL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; MyridaWeb/1.0)")
	req.Header.Set("Accept", "application/rss+xml, application/xml, text/xml")

	resp, err := s.newsClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("%s returned HTTP %d", spec.URL, resp.StatusCode)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	var doc rssDocument
	if err := xml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}

	items := make([]api.NewsItem, 0, len(doc.Channel.Items))
	perFeedLimit := spec.Limit
	if perFeedLimit <= 0 {
		perFeedLimit = 40
	}
	for _, it := range doc.Channel.Items {
		if len(items) >= perFeedLimit {
			break
		}
		title := cleanNewsText(it.Title)
		link := strings.TrimSpace(it.Link)
		published := parseNewsDate(it.PubDate)
		source := cleanNewsText(it.Source.Name)
		if source == "" {
			source = spec.Source
		}
		if source == "" {
			source = "Newswire"
		}
		if title == "" || lowValueNews(title, source) {
			continue
		}

		// Wire titles often append " - Source"; keep the headline clean while
		// preserving the source as metadata.
		title = trimSourceSuffix(title, source)

		summary := cleanNewsText(it.Description)
		titleCore := trimSourceSuffix(title, source)
		if strings.HasPrefix(strings.ToLower(summary), strings.ToLower(titleCore)) {
			rest := strings.TrimSpace(summary[len(titleCore):])
			rest = strings.TrimLeft(rest, "-–—|:·• ")
			rest = strings.TrimSpace(rest)
			if len(rest) < 56 || strings.EqualFold(rest, source) {
				summary = ""
			} else {
				summary = rest
			}
		}
		if len(summary) > 320 {
			summary = strings.TrimSpace(summary[:320]) + "…"
		}
		if strings.EqualFold(summary, title) {
			summary = ""
		}
		items = append(items, api.NewsItem{
			ID:          newsID(link, title),
			Title:       title,
			Link:        link,
			Source:      source,
			PublishedAt: published,
			Summary:     summary,
			Tickers:     append([]string(nil), spec.Tickers...),
		})
	}
	return items, nil
}

func normalizeNewsSymbols(raw string) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, part := range strings.Split(raw, ",") {
		sym := strings.ToUpper(strings.TrimSpace(part))
		if sym == "" {
			continue
		}
		if _, ok := seen[sym]; ok {
			continue
		}
		seen[sym] = struct{}{}
		out = append(out, sym)
		if len(out) >= maxNewsSymbols {
			break
		}
	}
	if len(out) == 0 {
		out = []string{"SPY", "QQQ", "NVDA"}
	}
	return out
}

func cleanNewsText(raw string) string {
	text := html.UnescapeString(raw)
	text = strings.ReplaceAll(text, "\u00a0", " ")
	text = strings.ReplaceAll(text, "\u2009", " ")
	text = htmlTagRE.ReplaceAllString(text, " ")
	text = spaceRunRE.ReplaceAllString(text, " ")
	return strings.TrimSpace(text)
}

func lowValueNews(title, source string) bool {
	lower := strings.ToLower(title)
	lowerSource := strings.ToLower(source)
	if strings.Contains(lowerSource, "stocktitan") || strings.Contains(lowerSource, "tradingview") {
		return true
	}
	if optionCodeRE.MatchString(title) || autoGenRE.MatchString(title) {
		return true
	}
	for _, marker := range []string{
		"meta_title_quote",
		"sec filings",
		"& sec ",
		"10-k",
		"10-q",
		"8-k",
		"13f",
		"def 14a",
		"sc 13",
		"form 4",
		"insider transactions",
		"stock quote &",
		"stock price, news, quote",
		"interactive stock chart",
		"stock chart |",
		"stock grant",
		"unit stock grant",
		"stock splits calendar",
		"what investors need to know",
		"outpaced the stock market",
		"outpaces the stock market",
		"outpaces stock market",
		"laps the stock market",
		"stock falls amid market",
		"stock dips while market",
		"exceeds market returns",
		"is leaving the market behind",
		"investors’ radar",
		"investors' radar",
		"here's what you should know",
		"here’s what you should know",
		"key facts to consider",
		"should you buy",
		"stock price |",
		"quotes & news",
		"back in stock",
		"on sale at",
		"retire a millionaire",
		"here's the math",
		"airtags",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func symbolCompanyName(symbol string) string {
	for _, item := range domain.CuratedUniverse {
		if strings.EqualFold(item.Symbol, symbol) {
			return item.Name
		}
	}
	return ""
}

func shortCompanyName(name string) string {
	trimmed := strings.TrimSpace(name)
	for _, suffix := range []string{
		" Corporation", " Incorporated", " Inc.", " Corp.", " Company", " plc", " Ltd.",
		" N.V.", " ETF Trust", " ETF", " Trust", " Holdings", " Holding", " Group",
		" Class B", " Class A",
	} {
		if idx := strings.Index(strings.ToLower(trimmed), strings.ToLower(suffix)); idx > 0 {
			trimmed = strings.TrimSpace(trimmed[:idx])
		}
	}
	if strings.EqualFold(trimmed, name) {
		return ""
	}
	return trimmed
}

func googleNewsFeed(query string) string {
	return "https://news.google.com/rss/search?q=" + url.QueryEscape(query) + "&hl=en-US&gl=US&ceid=US:en"
}

func trimSourceSuffix(title, source string) string {
	if source == "" {
		return title
	}
	for _, sep := range []string{" - ", " | ", " – ", " — "} {
		suffix := sep + source
		if strings.HasSuffix(strings.ToLower(title), strings.ToLower(suffix)) {
			return strings.TrimSpace(title[:len(title)-len(suffix)])
		}
	}
	return title
}

func parseNewsDate(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	for _, layout := range newsDateForm {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC()
		}
	}
	return time.Now().UTC()
}

func newsID(link, title string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(strings.ToLower(strings.TrimSpace(link))))
	_, _ = h.Write([]byte(strings.ToLower(strings.TrimSpace(title))))
	return fmt.Sprintf("%x", h.Sum64())
}

func dedupeNews(items []api.NewsItem) []api.NewsItem {
	seen := make(map[string]struct{}, len(items))
	out := make([]api.NewsItem, 0, len(items))
	for _, it := range items {
		key := strings.ToLower(spaceRunRE.ReplaceAllString(it.Title, " "))
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, it)
	}
	return out
}

func trimNews(items []api.NewsItem, limit int) []api.NewsItem {
	if len(items) > limit {
		return items[:limit]
	}
	return items
}
