package market

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/shopspring/decimal"
)

const defaultUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/128.0.0.0 Safari/537.36"

type YahooProvider struct {
	client   *http.Client
	baseURLs []string
}

func NewYahooProvider(client *http.Client) *YahooProvider {
	if client == nil {
		client = &http.Client{
			Timeout: 8 * time.Second,
		}
	}
	return &YahooProvider{
		client: client,
		baseURLs: []string{
			"https://query1.finance.yahoo.com",
			"https://query2.finance.yahoo.com",
		},
	}
}

// NewYahooProviderWithBaseURL is useful for custom proxies and unit test servers.
func NewYahooProviderWithBaseURL(baseURL string, client *http.Client) *YahooProvider {
	p := NewYahooProvider(client)
	p.baseURLs = []string{strings.TrimRight(baseURL, "/")}
	return p
}

func (y *YahooProvider) Name() string {
	return "Yahoo Finance"
}

func (y *YahooProvider) FetchQuote(ctx context.Context, symbol string) (domain.Quote, error) {
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	if symbol == "" {
		return domain.Quote{}, errors.New("empty symbol")
	}
	// range=1d ensures chartPreviousClose is the 1-day prior trading close.
	res, err := y.fetchChart(ctx, symbol, "1d", "1d")
	if err != nil {
		return domain.Quote{}, err
	}
	return res.quote, nil
}

func (y *YahooProvider) FetchQuotes(ctx context.Context, symbols []string) ([]domain.Quote, error) {
	unique := deduplicateSymbols(symbols)
	if len(unique) == 0 {
		return nil, nil
	}

	type result struct {
		quote domain.Quote
		err   error
	}

	results := make([]result, len(unique))
	sem := make(chan struct{}, 5) // bounded concurrency
	var wg sync.WaitGroup

	for i, sym := range unique {
		wg.Add(1)
		go func(idx int, s string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				results[idx] = result{err: ctx.Err()}
				return
			}
			q, err := y.FetchQuote(ctx, s)
			results[idx] = result{quote: q, err: err}
		}(i, sym)
	}
	wg.Wait()

	var quotes []domain.Quote
	var firstErr error
	for _, r := range results {
		if r.err != nil {
			if firstErr == nil {
				firstErr = r.err
			}
			continue
		}
		quotes = append(quotes, r.quote)
	}
	if len(quotes) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return quotes, firstErr
}

func (y *YahooProvider) FetchHistory(ctx context.Context, symbol string, tr domain.TimeRange) ([]domain.HistoricalPrice, *domain.Quote, error) {
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	if symbol == "" {
		return nil, nil, errors.New("empty symbol")
	}
	yahooRange := "1mo"
	switch tr {
	case domain.Range1W:
		yahooRange = "1mo" // fetch 1mo so weekends/holidays always have prior closes
	case domain.Range1M:
		yahooRange = "3mo"
	case domain.Range1Y:
		yahooRange = "1y"
	case domain.Range2Y:
		yahooRange = "2y"
	case domain.Range5Y, domain.RangeAll:
		yahooRange = "5y"
	}
	res, err := y.fetchChart(ctx, symbol, yahooRange, "1d")
	if err != nil {
		return nil, nil, err
	}
	return res.history, &res.quote, nil
}

type chartParsed struct {
	quote   domain.Quote
	history []domain.HistoricalPrice
}

type yahooChartEnvelope struct {
	Chart struct {
		Result []struct {
			Meta struct {
				Currency           string      `json:"currency"`
				Symbol             string      `json:"symbol"`
				ShortName          string      `json:"shortName"`
				LongName           string      `json:"longName"`
				RegularMarketPrice json.Number `json:"regularMarketPrice"`
				PreviousClose      json.Number `json:"previousClose"`
				ChartPreviousClose json.Number `json:"chartPreviousClose"`
			} `json:"meta"`
			Timestamp  []int64 `json:"timestamp"`
			Indicators struct {
				Quote []struct {
					Open   []*json.Number `json:"open"`
					High   []*json.Number `json:"high"`
					Low    []*json.Number `json:"low"`
					Close  []*json.Number `json:"close"`
					Volume []*json.Number `json:"volume"`
				} `json:"quote"`
			} `json:"indicators"`
		} `json:"result"`
		Error *struct {
			Code        string `json:"code"`
			Description string `json:"description"`
		} `json:"error"`
	} `json:"chart"`
}

func (y *YahooProvider) fetchChart(ctx context.Context, symbol, rangeParam, intervalParam string) (chartParsed, error) {
	var lastErr error
	escapedSym := url.PathEscape(symbol)
	for _, base := range y.baseURLs {
		endpoint := fmt.Sprintf("%s/v8/finance/chart/%s?range=%s&interval=%s&includePrePost=false",
			base, escapedSym, url.QueryEscape(rangeParam), url.QueryEscape(intervalParam))
		parsed, err := y.doChartRequest(ctx, symbol, rangeParam, endpoint)
		if err == nil {
			return parsed, nil
		}
		lastErr = err
	}
	return chartParsed{}, lastErr
}

func (y *YahooProvider) doChartRequest(ctx context.Context, requestedSymbol, rangeParam, endpoint string) (chartParsed, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return chartParsed{}, err
	}
	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := y.client.Do(req)
	if err != nil {
		return chartParsed{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return chartParsed{}, fmt.Errorf("yahoo HTTP %d for %s: %s", resp.StatusCode, requestedSymbol, strings.TrimSpace(string(body)))
	}

	dec := json.NewDecoder(resp.Body)
	dec.UseNumber()
	var env yahooChartEnvelope
	if err := dec.Decode(&env); err != nil {
		return chartParsed{}, fmt.Errorf("decode yahoo response for %s: %w", requestedSymbol, err)
	}
	if env.Chart.Error != nil {
		return chartParsed{}, fmt.Errorf("yahoo error for %s: %s", requestedSymbol, env.Chart.Error.Description)
	}
	if len(env.Chart.Result) == 0 {
		return chartParsed{}, fmt.Errorf("no market data found for %s", requestedSymbol)
	}

	r := env.Chart.Result[0]
	price, _ := parseJSONDecimal(r.Meta.RegularMarketPrice)

	var history []domain.HistoricalPrice
	if len(r.Indicators.Quote) > 0 {
		qInd := r.Indicators.Quote[0]
		closes := qInd.Close
		limit := len(r.Timestamp)
		if len(closes) < limit {
			limit = len(closes)
		}
		seenDate := make(map[string]int)
		for i := 0; i < limit; i++ {
			if closes[i] == nil {
				continue
			}
			val, ok := parseJSONDecimal(*closes[i])
			if !ok || !val.IsPositive() {
				continue
			}
			clsF, _ := val.Float64()
			opF := parseOptFloat(qInd.Open, i, clsF)
			hiF := parseOptFloat(qInd.High, i, clsF)
			loF := parseOptFloat(qInd.Low, i, clsF)
			volF := parseOptFloat(qInd.Volume, i, 0)
			dStr := time.Unix(r.Timestamp[i], 0).UTC().Format("2006-01-02")
			hp := domain.HistoricalPrice{
				Symbol:     requestedSymbol,
				Date:       dStr,
				OpenPrice:  opF,
				HighPrice:  hiF,
				LowPrice:   loF,
				ClosePrice: val,
				Volume:     volF,
			}
			if idx, exists := seenDate[dStr]; exists {
				history[idx] = hp
			} else {
				seenDate[dStr] = len(history)
				history = append(history, hp)
			}
		}
	}

	if !price.IsPositive() && len(history) > 0 {
		price = history[len(history)-1].ClosePrice
	}
	if !price.IsPositive() {
		return chartParsed{}, fmt.Errorf("invalid price returned for %s", requestedSymbol)
	}

	// Resolve 1-day previous close carefully:
	// On range=1d, chartPreviousClose is the 1-day prior trading close.
	// On multi-day ranges, prefer explicit previousClose or second-to-last daily bar.
	prevClose, hasPrev := parseJSONDecimal(r.Meta.PreviousClose)
	if !hasPrev || !prevClose.IsPositive() {
		if rangeParam == "1d" {
			prevClose, _ = parseJSONDecimal(r.Meta.ChartPreviousClose)
		} else if len(history) >= 2 {
			prevClose = history[len(history)-2].ClosePrice
		} else {
			prevClose, _ = parseJSONDecimal(r.Meta.ChartPreviousClose)
		}
	}
	if !prevClose.IsPositive() {
		prevClose = price
	}

	name := strings.TrimSpace(r.Meta.ShortName)
	if name == "" {
		name = strings.TrimSpace(r.Meta.LongName)
	}
	ccy := strings.ToUpper(strings.TrimSpace(r.Meta.Currency))
	if ccy == "" {
		ccy = "USD"
	}

	return chartParsed{
		quote: domain.Quote{
			Symbol:    requestedSymbol,
			Price:     price,
			PrevClose: prevClose,
			Currency:  ccy,
			Name:      name,
			FetchedAt: time.Now().UTC(),
		},
		history: history,
	}, nil
}

func parseOptFloat(arr []*json.Number, idx int, fallback float64) float64 {
	if idx < 0 || idx >= len(arr) || arr[idx] == nil {
		return fallback
	}
	v, err := arr[idx].Float64()
	if err != nil || v <= 0 {
		return fallback
	}
	return v
}

type yahooSearchEnvelope struct {
	Quotes []struct {
		Symbol    string `json:"symbol"`
		ShortName string `json:"shortname"`
		LongName  string `json:"longname"`
		ExchDisp  string `json:"exchDisp"`
		QuoteType string `json:"quoteType"`
	} `json:"quotes"`
}

// SearchTickers combines instant local catalog fuzzy search with Yahoo Finance's /v1/finance/search endpoint.
func (y *YahooProvider) SearchTickers(ctx context.Context, query string) ([]domain.TickerMatch, error) {
	q := strings.TrimSpace(query)
	local := domain.SearchLocalCatalog(q, 8)
	if q == "" {
		return local, nil
	}

	var remote []domain.TickerMatch
	var lastErr error
	for _, base := range y.baseURLs {
		endpoint := fmt.Sprintf("%s/v1/finance/search?q=%s&quotesCount=10&newsCount=0", base, url.QueryEscape(q))
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("User-Agent", defaultUserAgent)
		req.Header.Set("Accept", "application/json")

		resp, err := y.client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			lastErr = fmt.Errorf("yahoo search HTTP %d", resp.StatusCode)
			continue
		}
		var env yahooSearchEnvelope
		decErr := json.NewDecoder(resp.Body).Decode(&env)
		_ = resp.Body.Close()
		if decErr != nil {
			lastErr = decErr
			continue
		}
		for _, item := range env.Quotes {
			qt := strings.ToUpper(strings.TrimSpace(item.QuoteType))
			if qt != "EQUITY" && qt != "ETF" {
				continue
			}
			sym := strings.ToUpper(strings.TrimSpace(item.Symbol))
			if sym == "" {
				continue
			}
			name := strings.TrimSpace(item.ShortName)
			if name == "" {
				name = strings.TrimSpace(item.LongName)
			}
			remote = append(remote, domain.TickerMatch{
				Symbol:   sym,
				Name:     name,
				Exchange: strings.TrimSpace(item.ExchDisp),
				Type:     qt,
				Category: "Search",
			})
		}
		lastErr = nil
		break
	}

	// Merge remote + local deduplicated.
	seen := make(map[string]struct{})
	var merged []domain.TickerMatch
	for _, m := range append(local, remote...) {
		if _, ok := seen[m.Symbol]; ok {
			continue
		}
		seen[m.Symbol] = struct{}{}
		merged = append(merged, m)
		if len(merged) >= 10 {
			break
		}
	}
	return merged, lastErr
}

func parseJSONDecimal(n json.Number) (decimal.Decimal, bool) {
	s := strings.TrimSpace(n.String())
	if s == "" {
		return decimal.Zero, false
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return decimal.Zero, false
	}
	return d, true
}

func deduplicateSymbols(symbols []string) []string {
	seen := make(map[string]struct{}, len(symbols))
	out := make([]string, 0, len(symbols))
	for _, s := range symbols {
		clean := strings.ToUpper(strings.TrimSpace(s))
		if clean == "" {
			continue
		}
		if _, ok := seen[clean]; ok {
			continue
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
	}
	return out
}
