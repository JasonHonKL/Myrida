package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JasonHonKL/Myrida/internal/api"
)

func writeExecutable(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}
	return path
}

func TestAgentChatStreamsOpenCodeEvents(t *testing.T) {
	dir := t.TempDir()
	script := writeExecutable(t, dir, "fake-opencode", `#!/bin/sh
printf '%s\n' "$@" > "$0.args"
echo '{"type":"step_start","sessionID":"ses_test_session"}'
echo '{"type":"text","part":{"type":"text","text":"hello from agent"}}'
echo '{"type":"tool_use","part":{"id":"tool-1","tool":"read","state":{"status":"completed","input":{"path":"web/src/App.tsx"},"output":"`+strings.Repeat("x", 9000)+`"}}}'
echo '{"type":"step_finish","part":{"cost":0,"tokens":{"input":10,"output":2}}}'
`)
	srv := New(nil, nil, Config{Version: "test", AgentBin: script, AgentDir: dir})

	body, _ := json.Marshal(api.AgentChatRequest{SessionID: "ses_test_session", Message: "Reply with hello"})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/agent/chat", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if contentType := rec.Header().Get("Content-Type"); !strings.Contains(contentType, "text/event-stream") {
		t.Fatalf("Content-Type = %q", contentType)
	}
	response := rec.Body.String()
	for _, want := range []string{
		"event: session",
		`"session_id":"ses_test_session"`,
		"hello from agent",
		`"tool":"read"`,
		"event: done",
		`"exit_code":0`,
	} {
		if !strings.Contains(response, want) {
			t.Fatalf("stream missing %q\n%s", want, response)
		}
	}
	if strings.Contains(response, strings.Repeat("x", 5000)) {
		t.Fatal("tool output was not truncated before streaming")
	}

	argsRaw, err := os.ReadFile(script + ".args")
	if err != nil {
		t.Fatalf("read args: %v", err)
	}
	args := string(argsRaw)
	for _, want := range []string{"run", "--format", "json", "--agent", "plan", "--session", "ses_test_session", "Reply with hello"} {
		if !strings.Contains(args, want) {
			t.Fatalf("agent args missing %q:\n%s", want, args)
		}
	}
}

func TestAgentChatGeneratesValidSession(t *testing.T) {
	dir := t.TempDir()
	script := writeExecutable(t, dir, "fake-opencode", `#!/bin/sh
echo '{"type":"text","part":{"type":"text","text":"ok"}}'
`)
	srv := New(nil, nil, Config{Version: "test", AgentBin: script, AgentDir: dir})
	body, _ := json.Marshal(api.AgentChatRequest{SessionID: "not-a-session", Message: "hello"})
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/agent/chat", strings.NewReader(string(body))))

	if !strings.Contains(rec.Body.String(), "ses_myrida_") {
		t.Fatalf("expected generated session id, got:\n%s", rec.Body.String())
	}
}

func TestAgentStatus(t *testing.T) {
	dir := t.TempDir()
	script := writeExecutable(t, dir, "fake-opencode", "#!/bin/sh\necho 'opencode 2.5.1'\n")
	srv := New(nil, nil, Config{Version: "test", AgentBin: script, AgentDir: dir})
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/agent/status", nil))

	var status api.AgentStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if !status.Available || status.Version != "opencode 2.5.1" || status.Agent != "plan" || status.Mode != "read-only" {
		t.Fatalf("unexpected status: %+v", status)
	}
}

func TestAgentStatusMissingBinary(t *testing.T) {
	srv := New(nil, nil, Config{Version: "test", AgentBin: filepath.Join(t.TempDir(), "missing")})
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/agent/status", nil))

	var status api.AgentStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if status.Available || status.Error == "" {
		t.Fatalf("expected unavailable status, got %+v", status)
	}
}

func TestSanitizeAgentEvent(t *testing.T) {
	long := strings.Repeat("a", 10000)
	raw := `{"type":"tool_use","part":{"tool":"read","state":{"status":"completed","output":"` + long + `"}}}`
	sanitized := sanitizeAgentEvent([]byte(raw))
	if len(sanitized) >= len(raw) {
		t.Fatalf("event was not shortened: %d >= %d", len(sanitized), len(raw))
	}
	var event map[string]any
	if err := json.Unmarshal(sanitized, &event); err != nil {
		t.Fatalf("sanitized event is not JSON: %v", err)
	}
	if !strings.Contains(string(sanitized), "[truncated]") {
		t.Fatalf("expected truncation marker in %s", sanitized)
	}
}
