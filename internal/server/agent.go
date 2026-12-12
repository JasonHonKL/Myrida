package server

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/JasonHonKL/Myrida/internal/api"
)

const (
	agentTitle       = "Myrida Desk Agent"
	agentTimeout     = 10 * time.Minute
	agentMaxMessage  = 96 << 10
	agentMaxLineSize = 16 << 20
	agentMaxToolOut  = 4000
)

var agentSessionPattern = regexp.MustCompile(`^ses_[A-Za-z0-9_-]{4,96}$`)

type agentSSEWriter struct {
	writer  http.ResponseWriter
	flusher http.Flusher
}

func (s agentSSEWriter) event(name string, payload any) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	s.raw(name, raw)
}

func (s agentSSEWriter) raw(name string, payload []byte) {
	if name != "" {
		_, _ = fmt.Fprintf(s.writer, "event: %s\n", name)
	}
	_, _ = fmt.Fprintf(s.writer, "data: %s\n\n", payload)
	s.flusher.Flush()
}

func (s *Server) agentBinary() string {
	if strings.TrimSpace(s.cfg.AgentBin) != "" {
		return strings.TrimSpace(s.cfg.AgentBin)
	}
	if fromEnv := strings.TrimSpace(os.Getenv("MYRIDA_OPENCODE_BIN")); fromEnv != "" {
		return fromEnv
	}
	return "opencode"
}

func (s *Server) agentWorkDir() string {
	if strings.TrimSpace(s.cfg.AgentDir) != "" {
		return s.cfg.AgentDir
	}
	if cwd, err := os.Getwd(); err == nil {
		return cwd
	}
	return "."
}

func newAgentSessionID() string {
	var raw [12]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return fmt.Sprintf("ses_myrida_%d", time.Now().UnixNano())
	}
	return "ses_myrida_" + hex.EncodeToString(raw[:])
}

// handleAgentStatus reports whether the local OpenCode CLI can be reached.
func (s *Server) handleAgentStatus(w http.ResponseWriter, r *http.Request) {
	binary := s.agentBinary()
	response := api.AgentStatusResponse{
		Agent:   "plan",
		Mode:    "read-only",
		WorkDir: s.agentWorkDir(),
	}
	path, err := exec.LookPath(binary)
	if err != nil {
		response.Error = fmt.Sprintf("opencode CLI not found (%s)", binary)
		writeJSON(w, http.StatusOK, response)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		response.Error = fmt.Sprintf("opencode CLI is not runnable: %v", err)
		writeJSON(w, http.StatusOK, response)
		return
	}
	response.Available = true
	response.Version = strings.TrimSpace(string(out))
	writeJSON(w, http.StatusOK, response)
}

// handleAgentChat streams an OpenCode run as Server-Sent Events. OpenCode owns
// the agent loop, tools, compaction and session persistence; Myrida only adds
// the live desk context and renders the stream.
func (s *Server) handleAgentChat(w http.ResponseWriter, r *http.Request) {
	var req api.AgentChatRequest
	body := http.MaxBytesReader(w, r.Body, agentMaxMessage)
	if err := json.NewDecoder(body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid agent request: %w", err))
		return
	}
	message := strings.TrimSpace(req.Message)
	if message == "" {
		writeErr(w, http.StatusBadRequest, errors.New("agent message is required"))
		return
	}
	if len(message) > agentMaxMessage {
		writeErr(w, http.StatusRequestEntityTooLarge, errors.New("agent message is too large"))
		return
	}

	sessionID := strings.TrimSpace(req.SessionID)
	if !agentSessionPattern.MatchString(sessionID) {
		sessionID = newAgentSessionID()
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, errors.New("streaming is not supported by this server"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	stream := agentSSEWriter{writer: w, flusher: flusher}
	stream.event("session", map[string]any{
		"session_id": sessionID,
		"agent":      "plan",
		"mode":       "read-only",
	})

	s.agentMu.Lock()
	if s.agentActive == nil {
		s.agentActive = make(map[string]struct{})
	}
	if _, busy := s.agentActive[sessionID]; busy {
		s.agentMu.Unlock()
		stream.event("error", map[string]any{"message": "this agent session is already responding"})
		stream.event("done", map[string]any{"exit_code": -1})
		return
	}
	s.agentActive[sessionID] = struct{}{}
	s.agentMu.Unlock()
	defer func() {
		s.agentMu.Lock()
		delete(s.agentActive, sessionID)
		s.agentMu.Unlock()
	}()

	binary := s.agentBinary()
	path, err := exec.LookPath(binary)
	if err != nil {
		stream.event("error", map[string]any{"message": fmt.Sprintf("opencode CLI not found: %s", binary)})
		stream.event("done", map[string]any{"exit_code": -1, "error": "opencode CLI not found"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), agentTimeout)
	defer cancel()
	args := []string{
		"run",
		"--format", "json",
		"--agent", "plan",
		"--session", sessionID,
		"--title", agentTitle,
		message,
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = s.agentWorkDir()
	cmd.Env = append(os.Environ(), "NO_COLOR=1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stream.event("error", map[string]any{"message": fmt.Sprintf("open agent stdout: %v", err)})
		stream.event("done", map[string]any{"exit_code": -1})
		return
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		stream.event("error", map[string]any{"message": fmt.Sprintf("start opencode: %v", err)})
		stream.event("done", map[string]any{"exit_code": -1})
		return
	}

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64<<10), agentMaxLineSize)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		stream.raw("", sanitizeAgentEvent(line))
	}

	scanErr := scanner.Err()
	waitErr := cmd.Wait()
	exitCode := 0
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
	}
	done := map[string]any{
		"exit_code": exitCode,
		"cancelled": r.Context().Err() != nil || errors.Is(ctx.Err(), context.Canceled),
	}
	if ctx.Err() == context.DeadlineExceeded {
		done["error"] = "agent timed out"
	} else if waitErr != nil {
		detail := strings.TrimSpace(stderr.String())
		if len(detail) > 1200 {
			detail = detail[len(detail)-1200:]
		}
		if detail == "" {
			detail = waitErr.Error()
		}
		done["error"] = detail
	}
	if scanErr != nil {
		done["error"] = fmt.Sprintf("agent stream closed: %v", scanErr)
	}
	stream.event("done", done)
}

// sanitizeAgentEvent keeps long tool dumps out of the browser stream while
// preserving every field the UI needs to render progress.
func sanitizeAgentEvent(line []byte) []byte {
	var event map[string]any
	if err := json.Unmarshal(line, &event); err != nil {
		wrapped, _ := json.Marshal(map[string]string{"type": "log", "text": truncateText(string(line), 1200)})
		return wrapped
	}
	if text, ok := event["text"].(string); ok && len(text) > 200<<10 {
		event["text"] = truncateText(text, 200<<10)
	}
	part, _ := event["part"].(map[string]any)
	if part == nil {
		out, _ := json.Marshal(event)
		return out
	}
	if text, ok := part["text"].(string); ok && len(text) > 200<<10 {
		part["text"] = truncateText(text, 200<<10)
	}
	if state, ok := part["state"].(map[string]any); ok {
		if output, ok := state["output"].(string); ok && len(output) > agentMaxToolOut {
			state["output"] = truncateText(output, agentMaxToolOut)
		}
	}
	out, _ := json.Marshal(event)
	return out
}

func truncateText(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	if limit <= 24 {
		return value[:limit]
	}
	return value[:limit-20] + "\n…[truncated]"
}
