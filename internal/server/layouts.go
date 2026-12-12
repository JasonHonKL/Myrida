package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/JasonHonKL/Myrida/internal/api"
	"github.com/JasonHonKL/Myrida/internal/domain"
)

func monitorLayoutResponse(layout domain.MonitorLayout) api.MonitorLayoutResponse {
	config := json.RawMessage(layout.ConfigJSON)
	if !json.Valid(config) {
		config = json.RawMessage(`{"panels":{}}`)
	}
	return api.MonitorLayoutResponse{
		ID:        layout.ID,
		Name:      layout.Name,
		Config:    config,
		CreatedAt: layout.CreatedAt,
		UpdatedAt: layout.UpdatedAt,
	}
}

func (s *Server) handleListMonitorLayouts(w http.ResponseWriter, r *http.Request) {
	layouts, err := s.store.ListMonitorLayouts()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	out := make([]api.MonitorLayoutResponse, 0, len(layouts))
	for _, layout := range layouts {
		out = append(out, monitorLayoutResponse(layout))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleSaveMonitorLayout(w http.ResponseWriter, r *http.Request) {
	var req api.SaveMonitorLayoutRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 96<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid layout payload: %w", err))
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 80 {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("layout name is required and must be at most 80 characters"))
		return
	}
	if err := validateMonitorLayoutConfig(req.Config); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	layout, err := s.store.SaveMonitorLayout(name, string(req.Config))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, monitorLayoutResponse(layout))
}

func (s *Server) handleDeleteMonitorLayout(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid layout id"))
		return
	}
	if err := s.store.DeleteMonitorLayout(id); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func validateMonitorLayoutConfig(raw json.RawMessage) error {
	if len(raw) == 0 {
		return fmt.Errorf("layout config is required")
	}
	if len(raw) > 64<<10 {
		return fmt.Errorf("layout config is too large")
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return fmt.Errorf("layout config must be a JSON object")
	}
	panelsRaw, ok := root["panels"]
	if !ok {
		return fmt.Errorf("layout config must contain panels")
	}
	var panels map[string]struct {
		Enabled bool `json:"enabled"`
		Span    int  `json:"span"`
	}
	if err := json.Unmarshal(panelsRaw, &panels); err != nil {
		return fmt.Errorf("layout panels must be an object")
	}
	if len(panels) == 0 || len(panels) > 40 {
		return fmt.Errorf("layout must contain between 1 and 40 panels")
	}
	for id, panel := range panels {
		if strings.TrimSpace(id) == "" || len(id) > 40 {
			return fmt.Errorf("invalid panel id")
		}
		switch panel.Span {
		case 4, 6, 8, 12:
		default:
			return fmt.Errorf("panel %q has invalid span %d", id, panel.Span)
		}
	}
	return nil
}
