package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/JasonHonKL/Myrida/internal/api"
	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/JasonHonKL/Myrida/internal/portfolio"
)

const streamTickInterval = 5 * time.Second

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, fmt.Errorf("streaming unsupported"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprint(w, "retry: 4000\n\n")
	flusher.Flush()

	write := func(event string, payload any) bool {
		raw, err := json.Marshal(payload)
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, raw); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	if !write("snapshot", s.liveSnapshot()) {
		return
	}
	// Track alerts that already fired before this client connected; only new
	// triggers are pushed as alert events.
	seenAlerts := make(map[int64]bool)
	if alerts, err := s.store.ListPriceAlerts(); err == nil {
		for _, alert := range alerts {
			if alert.Status == domain.AlertTriggered {
				seenAlerts[alert.ID] = true
			}
		}
	}
	ticker := time.NewTicker(streamTickInterval)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			if !write("tick", s.liveSnapshot()) {
				return
			}
			if fired := s.pendingTriggeredAlerts(seenAlerts); len(fired) > 0 {
				if !write("alert", fired) {
					return
				}
			}
		}
	}
}

func (s *Server) liveSnapshot() api.LiveSnapshot {
	base := s.store.BaseCurrency()
	accounts, _ := s.store.ListAccounts()
	holdings, _ := s.store.ListHoldings()
	quotes, _ := s.store.GetQuotesMap()
	summary := portfolio.ComputeSummary(base, 0, accounts, holdings, quotes)

	s.mu.RLock()
	refreshing := s.activeRefreshes > 0
	lastSync := s.lastSyncAt
	s.mu.RUnlock()
	if lastSync == nil && summary.LastQuoteTime != nil {
		lastSync = summary.LastQuoteTime
	}

	positions := make([]api.LivePosition, 0, len(summary.Holdings))
	for i, holding := range summary.Holdings {
		if i >= 20 {
			break
		}
		price, _ := holding.LatestPrice.Float64()
		positions = append(positions, api.LivePosition{
			Symbol:       holding.Symbol,
			Name:         holding.Name,
			Price:        price,
			DayChangePct: holding.DayChangePct.InexactFloat64(),
			ValueBase:    holding.ValueBase.InexactFloat64(),
			WeightPct:    holding.WeightNetWorth.InexactFloat64(),
			Shares:       holding.Shares.InexactFloat64(),
		})
	}

	return api.LiveSnapshot{
		ServerTime:    time.Now().UTC(),
		LastSyncAt:    lastSync,
		Refreshing:    refreshing,
		BaseCurrency:  base,
		NetWorth:      summary.TotalNetWorth.InexactFloat64(),
		DayChangeBase: summary.DayChangeBase.InexactFloat64(),
		DayChangePct:  summary.DayChangePct.InexactFloat64(),
		CashPct:       summary.CashPct.InexactFloat64(),
		MarketTape:    buildMarketTape(quotes),
		Positions:     positions,
	}
}

var factorSymbols = []string{"SPY", "QQQ", "TLT", "GLD", "IWM"}

func factorDayReturns(quotes map[string]domain.Quote) map[string]float64 {
	returns := make(map[string]float64, len(factorSymbols))
	for _, symbol := range factorSymbols {
		quote, ok := quotes[symbol]
		if !ok || !quote.Price.IsPositive() || !quote.PrevClose.IsPositive() {
			continue
		}
		price, _ := quote.Price.Float64()
		prev, _ := quote.PrevClose.Float64()
		if prev > 0 {
			returns[symbol] = (price/prev - 1.0) * 100.0
		}
	}
	return returns
}

func buildMarketTape(quotes map[string]domain.Quote) []api.MarketTapeItem {
	tape := make([]api.MarketTapeItem, 0, len(marketTapeSpecs))
	for _, spec := range marketTapeSpecs {
		item := api.MarketTapeItem{Symbol: spec.Symbol, Label: spec.Label}
		if quote, ok := quotes[spec.Symbol]; ok && quote.Price.IsPositive() {
			price, _ := quote.Price.Float64()
			prev, _ := quote.PrevClose.Float64()
			change := 0.0
			if prev > 0 {
				change = ((price / prev) - 1.0) * 100.0
			}
			item.Price = price
			item.DayChangePct = change
			item.HasQuote = true
		}
		tape = append(tape, item)
	}
	return tape
}
