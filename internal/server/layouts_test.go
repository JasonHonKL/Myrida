package server

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/JasonHonKL/Myrida/internal/api"
	"github.com/JasonHonKL/Myrida/internal/store"
)

func TestMonitorLayoutPersistence(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "layouts.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	srv := New(st, nil, Config{Version: "test"})

	config := json.RawMessage(`{"panels":{"positions":{"enabled":true,"span":6},"risk":{"enabled":true,"span":6},"orders":{"enabled":true,"span":12}}}`)
	rec := orderRequest(t, srv, http.MethodPost, "/api/v1/monitor/layouts", api.SaveMonitorLayoutRequest{Name: "Risk desk", Config: config})
	if rec.Code != http.StatusOK {
		t.Fatalf("save layout status = %d: %s", rec.Code, rec.Body.String())
	}
	var saved api.MonitorLayoutResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &saved); err != nil {
		t.Fatalf("decode saved layout: %v", err)
	}
	if saved.ID == 0 || saved.Name != "Risk desk" {
		t.Fatalf("unexpected saved layout: %+v", saved)
	}

	listRec := orderRequest(t, srv, http.MethodGet, "/api/v1/monitor/layouts", nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list layouts status = %d", listRec.Code)
	}
	var listed []api.MonitorLayoutResponse
	if err := json.Unmarshal(listRec.Body.Bytes(), &listed); err != nil || len(listed) != 1 {
		t.Fatalf("listed layouts = %+v, err=%v", listed, err)
	}

	updated := json.RawMessage(`{"panels":{"positions":{"enabled":true,"span":12},"orders":{"enabled":false,"span":8}}}`)
	rec = orderRequest(t, srv, http.MethodPost, "/api/v1/monitor/layouts", api.SaveMonitorLayoutRequest{Name: "Risk desk", Config: updated})
	if rec.Code != http.StatusOK {
		t.Fatalf("update layout status = %d: %s", rec.Code, rec.Body.String())
	}
	listRec = orderRequest(t, srv, http.MethodGet, "/api/v1/monitor/layouts", nil)
	if err := json.Unmarshal(listRec.Body.Bytes(), &listed); err != nil || len(listed) != 1 {
		t.Fatalf("upsert should keep one layout, got %d (%v)", len(listed), err)
	}
	var panels map[string]struct {
		Enabled bool `json:"enabled"`
		Span    int  `json:"span"`
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(listed[0].Config, &root); err != nil {
		t.Fatalf("decode config root: %v", err)
	}
	if err := json.Unmarshal(root["panels"], &panels); err != nil {
		t.Fatalf("decode panels: %v", err)
	}
	if panels["positions"].Span != 12 || panels["orders"].Enabled {
		t.Fatalf("upsert did not update config: %+v", panels)
	}

	bad := json.RawMessage(`{"panels":{"positions":{"enabled":true,"span":5}}}`)
	rec = orderRequest(t, srv, http.MethodPost, "/api/v1/monitor/layouts", api.SaveMonitorLayoutRequest{Name: "Bad", Config: bad})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid span status = %d, want 400: %s", rec.Code, rec.Body.String())
	}

	rec = orderRequest(t, srv, http.MethodDelete, "/api/v1/monitor/layouts/"+jsonNumber(saved.ID), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete layout status = %d: %s", rec.Code, rec.Body.String())
	}
	listRec = orderRequest(t, srv, http.MethodGet, "/api/v1/monitor/layouts", nil)
	if err := json.Unmarshal(listRec.Body.Bytes(), &listed); err != nil || len(listed) != 0 {
		t.Fatalf("layouts after delete = %+v, err=%v", listed, err)
	}
}

func jsonNumber(value int64) string {
	return strconv.FormatInt(value, 10)
}
