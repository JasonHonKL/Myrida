package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/JasonHonKL/Myrida/internal/api"
	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/shopspring/decimal"
)

type dividendResult struct {
	Symbol   string                    `json:"symbol"`
	PerShare decimal.Decimal           `json:"per_share"`
	Entries  []domain.PaperLedgerEntry `json:"entries"`
	Total    decimal.Decimal           `json:"total"`
	Skipped  []string                  `json:"skipped,omitempty"`
}

func (s *Server) handleListPaperLedger(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if value, err := strconv.Atoi(raw); err == nil {
			limit = value
		}
	}
	entries, err := s.store.ListPaperLedgerEntries(limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if entries == nil {
		entries = []domain.PaperLedgerEntry{}
	}
	writeJSON(w, http.StatusOK, entries)
}

// handlePostPaperDividend applies a manual cash dividend to every open paper
// position in the symbol. Long holders receive cash; short sellers pay it.
func (s *Server) handlePostPaperDividend(w http.ResponseWriter, r *http.Request) {
	var req api.PostPaperDividendRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid dividend: %w", err))
		return
	}
	symbol := strings.ToUpper(strings.TrimSpace(req.Symbol))
	if symbol == "" || len(symbol) > 20 {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("symbol is required"))
		return
	}
	if !req.PerShare.IsPositive() || req.PerShare.GreaterThan(decimal.NewFromInt(10_000)) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("dividend per share must be greater than zero"))
		return
	}
	req.Notes = strings.TrimSpace(req.Notes)
	if len(req.Notes) > 200 {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("notes are limited to 200 characters"))
		return
	}
	quotes, _ := s.store.GetQuotesMap()
	quote, hasQuote := quotes[symbol]
	holdings, err := s.store.ListHoldings()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	s.orderMu.Lock()
	defer s.orderMu.Unlock()
	result := dividendResult{Symbol: symbol, PerShare: req.PerShare, Entries: []domain.PaperLedgerEntry{}, Total: decimal.Zero}
	for _, holding := range holdings {
		if !strings.EqualFold(holding.Symbol, symbol) || holding.Shares.IsZero() {
			continue
		}
		account, err := s.store.GetAccount(holding.AccountID)
		if err != nil {
			result.Skipped = append(result.Skipped, fmt.Sprintf("account %d missing", holding.AccountID))
			continue
		}
		if account.Type != domain.AccountBroker {
			result.Skipped = append(result.Skipped, fmt.Sprintf("%s is not a broker account", account.Name))
			continue
		}
		if hasQuote && quote.Currency != "" && !strings.EqualFold(quote.Currency, account.Currency) {
			result.Skipped = append(result.Skipped, fmt.Sprintf("%s is %s, dividend is %s", account.Name, account.Currency, quote.Currency))
			continue
		}
		amount := holding.Shares.Mul(req.PerShare).Round(2)
		if amount.IsZero() {
			continue
		}
		if err := s.store.UpdateAccount(account.ID, account.Name, account.Currency, account.CashBalance.Add(amount)); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		label := "long"
		if holding.Shares.IsNegative() {
			label = "short"
		}
		description := fmt.Sprintf("%s dividend @ %s/share · %s %s", symbol, req.PerShare.StringFixed(4), holding.Shares.Abs().String(), label)
		if req.Notes != "" {
			description += " · " + req.Notes
		}
		entry, err := s.store.AddPaperLedgerEntry(domain.PaperLedgerEntry{
			AccountID:   account.ID,
			AccountName: account.Name,
			Symbol:      symbol,
			EntryType:   "DIVIDEND",
			Amount:      amount,
			Description: description,
		})
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		result.Entries = append(result.Entries, entry)
		result.Total = result.Total.Add(amount)
	}
	if len(result.Entries) == 0 {
		writeErr(w, http.StatusUnprocessableEntity, fmt.Errorf("no open %s positions to receive the dividend", symbol))
		return
	}
	s.recordTodaySnapshot()
	writeJSON(w, http.StatusCreated, result)
}
