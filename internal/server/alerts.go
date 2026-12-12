package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/JasonHonKL/Myrida/internal/api"
	"github.com/JasonHonKL/Myrida/internal/domain"
)

// alertResponse enriches a stored alert with the latest cached quote so the UI
// can show how far the price is from the trigger without a second request.
func alertResponse(alert domain.PriceAlert, quotes map[string]domain.Quote) api.PriceAlert {
	out := api.PriceAlert{
		ID:             alert.ID,
		Symbol:         alert.Symbol,
		Condition:      alert.Condition,
		Target:         alert.Target,
		Note:           alert.Note,
		Status:         alert.Status,
		CreatedAt:      alert.CreatedAt,
		TriggeredAt:    alert.TriggeredAt,
		TriggeredPrice: alert.TriggeredPrice,
	}
	if quote, ok := quotes[alert.Symbol]; ok && quote.Price.IsPositive() {
		price := quote.Price
		out.LastPrice = &price
	}
	return out
}

func (s *Server) alertResponses(alerts []domain.PriceAlert, quotes map[string]domain.Quote) []api.PriceAlert {
	out := make([]api.PriceAlert, 0, len(alerts))
	for _, alert := range alerts {
		out = append(out, alertResponse(alert, quotes))
	}
	return out
}

// evaluatePriceAlerts runs the stored alert rules against the latest quotes and
// returns the alerts that just fired.
func (s *Server) evaluatePriceAlerts(quotes []domain.Quote) []domain.PriceAlert {
	if len(quotes) == 0 {
		return nil
	}
	quoteMap := make(map[string]domain.Quote, len(quotes))
	for _, quote := range quotes {
		quoteMap[quote.Symbol] = quote
	}
	fired, err := s.store.EvaluatePriceAlerts(quoteMap)
	if err != nil {
		return nil
	}
	return fired
}

func (s *Server) handleListPriceAlerts(w http.ResponseWriter, _ *http.Request) {
	alerts, err := s.store.ListPriceAlerts()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	quotes, _ := s.store.GetQuotesMap()
	writeJSON(w, http.StatusOK, s.alertResponses(alerts, quotes))
}

func (s *Server) handleCreatePriceAlert(w http.ResponseWriter, r *http.Request) {
	var req api.CreatePriceAlertRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid alert payload: %w", err))
		return
	}
	alert, err := s.store.CreatePriceAlert(req.Symbol, req.Condition, req.Target, req.Note)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	// Evaluate immediately against the cached quote. If the level is already
	// met the ticket comes back TRIGGERED; otherwise the next sync arms it.
	quotes, _ := s.store.GetQuotesMap()
	_, _ = s.store.EvaluatePriceAlerts(quotes)
	alert, _ = s.store.GetPriceAlert(alert.ID)

	if _, ok := quotes[alert.Symbol]; !ok {
		s.triggerAsyncSync(false, []string{alert.Symbol}, domain.Range1Y)
	}
	writeJSON(w, http.StatusCreated, alertResponse(alert, quotes))
}

func (s *Server) handleDeletePriceAlert(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid alert id"))
		return
	}
	if err := s.store.DeletePriceAlert(id); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleRearmPriceAlert(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid alert id"))
		return
	}
	alert, err := s.store.RearmPriceAlert(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	quotes, _ := s.store.GetQuotesMap()
	writeJSON(w, http.StatusOK, alertResponse(alert, quotes))
}

// pendingTriggeredAlerts returns triggered alerts not yet reported on a stream
// and records them in seen so each SSE client receives every alert once.
func (s *Server) pendingTriggeredAlerts(seen map[int64]bool) []api.PriceAlert {
	alerts, err := s.store.ListPriceAlerts()
	if err != nil {
		return nil
	}
	quotes, _ := s.store.GetQuotesMap()
	var fresh []api.PriceAlert
	for _, alert := range alerts {
		if alert.Status != domain.AlertTriggered || seen[alert.ID] {
			continue
		}
		seen[alert.ID] = true
		fresh = append(fresh, alertResponse(alert, quotes))
	}
	return fresh
}
