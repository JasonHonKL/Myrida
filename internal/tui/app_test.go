package tui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JasonHonKL/Myrida/internal/client"
	"github.com/JasonHonKL/Myrida/internal/server"
	"github.com/JasonHonKL/Myrida/internal/store"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func execCmd(m *AppModel, cmd tea.Cmd) {
	for i := 0; i < 6 && cmd != nil; i++ {
		msg := cmd()
		if msg == nil {
			return
		}
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, sub := range batch {
				execCmd(m, sub)
			}
			return
		}
		_, cmd = m.Update(msg)
	}
}

func sendKeyAndExec(m *AppModel, k string) {
	var msg tea.KeyMsg
	switch k {
	case "enter":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	case "tab":
		msg = tea.KeyMsg{Type: tea.KeyTab}
	case "esc":
		msg = tea.KeyMsg{Type: tea.KeyEsc}
	case "down":
		msg = tea.KeyMsg{Type: tea.KeyDown}
	case "up":
		msg = tea.KeyMsg{Type: tea.KeyUp}
	default:
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
	}
	_, cmd := m.Update(msg)
	execCmd(m, cmd)
}

func typeTextAndExec(m *AppModel, s string) {
	for _, r := range s {
		sendKeyAndExec(m, string(r))
	}
}

func TestClientServerBloombergWorkstationFlow(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "tui_cs_test.db"))
	if err != nil {
		t.Fatalf("open test store: %v", err)
	}
	defer st.Close()

	srv := server.New(st, nil, server.Config{Version: "0.3.0-test", PollInterval: time.Minute})
	cl := client.NewHandlerClient(srv.Handler(), "test-daemon")

	app := NewAppModel(cl)
	_, _ = app.Update(tea.WindowSizeMsg{Width: 136, Height: 40})

	// 1. Brand-new user sees welcoming First-Run Interactive Onboarding Launchpad automatically!
	v0 := app.View()
	if app.modal.kind != modalOnboarding || !strings.Contains(v0, "Instant Tour") {
		t.Fatalf("expected First-Run Onboarding Launchpad modal on fresh DB, got:\n%s", v0)
	}

	// 2. Press '1' to choose "Instant Tour — Load Sample Quant Portfolio"
	sendKeyAndExec(app, "1")
	if len(app.ws.Accounts) != 4 || !app.ws.PortfolioRisk.HasData {
		t.Fatalf("expected 4 demo accounts and full VaR/Beta risk metrics, got accts=%d risk=%+v", len(app.ws.Accounts), app.ws.PortfolioRisk)
	}
	ovView := app.View()
	if !strings.Contains(ovView, "VaR") || !strings.Contains(ovView, "SPY") {
		t.Fatalf("expected VaR risk pulse and SPY Bloomberg market tape in Overview, got:\n%s", ovView)
	}

	// 3. Mouse click on top navigation bar Tab 5 ("5 Quote <DES>")!
	if len(app.tabRegions) < 5 {
		t.Fatalf("expected 5 clickable tab regions, got %d", len(app.tabRegions))
	}
	tab5 := app.tabRegions[4]
	_, mCmd := app.Update(tea.MouseMsg{
		X:      tab5.startX + 2,
		Y:      0,
		Button: tea.MouseButtonLeft,
		Action: tea.MouseActionPress,
	})
	execCmd(app, mCmd)
	if app.activeTab != tabQuote {
		t.Fatalf("expected mouse click to switch to tabQuote, got %d", app.activeTab)
	}
	quoteView := app.View()
	if !strings.Contains(quoteView, "OHLC Candlestick Chart") || !strings.Contains(quoteView, "Multi-Strategy Consensus Matrix") {
		t.Fatalf("expected Candlestick chart and Multi-Strategy Consensus Matrix in Quote <DES>, got:\n%s", quoteView)
	}
	// Cycle chart mode in Quote <DES>: candle -> braille -> arc
	sendKeyAndExec(app, "g")
	sendKeyAndExec(app, "g")

	// 4. Open Bloomberg <GO> Omnibox ('/'), type "AAPL", press Enter -> opens AAPL <DES>!
	sendKeyAndExec(app, "/")
	typeTextAndExec(app, "AAPL")
	sendKeyAndExec(app, "enter")
	if app.activeTab != tabQuote || app.quoteSymbol != "AAPL" {
		t.Fatalf("expected Omnibox AAPL <GO> to open AAPL <DES>, got tab=%d sym=%s", app.activeTab, app.quoteSymbol)
	}

	// 5. Switch to Tab 4 (Quant Lab), verify Walk-Forward OOS & Kelly %, write custom DSL strategy, and export CSV+JSON!
	sendKeyAndExec(app, "4")
	btView := app.View()
	if !strings.Contains(btView, "Walk-Fwd OOS") || !strings.Contains(btView, "Kelly / Exp") {
		t.Fatalf("expected Walk-Fwd OOS and Kelly / Exp in Quant Lab tearsheet, got:\n%s", btView)
	}

	sendKeyAndExec(app, "n")
	app.modal.inputs[0].SetValue("Bloomberg Custom Alpha")
	app.modal.inputs[1].SetValue("RSI pullback inside trend")
	app.modal.inputs[2].SetValue("rsi(14) < 46 and close > sma(20)")
	app.modal.inputs[3].SetValue("rsi(14) > 70 or cross_down(close, sma(20))")
	sendKeyAndExec(app, "enter")

	stCur, ok := app.activeStrategy()
	if !ok || stCur.Name != "Bloomberg Custom Alpha" {
		t.Fatalf("expected custom strategy saved via server REST API, got %+v", stCur)
	}

	sendKeyAndExec(app, "E")
	if !strings.Contains(app.statusMsg, "Exported") {
		t.Fatalf("expected export confirmation status, got %q", app.statusMsg)
	}
}

func TestRenaissanceWorkspacesAndStrictGeometry(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "tui_ren_test.db"))
	if err != nil {
		t.Fatalf("open test store: %v", err)
	}
	defer st.Close()

	srv := server.New(st, nil, server.Config{Version: "0.4.0-test", PollInterval: time.Minute})
	cl := client.NewHandlerClient(srv.Handler(), "test-daemon")

	app := NewAppModel(cl)
	_, _ = app.Update(tea.WindowSizeMsg{Width: 136, Height: 40})
	sendKeyAndExec(app, "1") // Load Sample Quant Portfolio

	// Check all 9 tabs at 136x40 and 84x26 for strict lipgloss.Height == height
	sizes := []struct{ w, h int }{{136, 40}, {84, 26}}
	for _, sz := range sizes {
		_, _ = app.Update(tea.WindowSizeMsg{Width: sz.w, Height: sz.h})
		for tabKey := 1; tabKey <= 9; tabKey++ {
			sendKeyAndExec(app, string(rune('0'+tabKey)))
			v := app.View()
			if gotH := lipgloss.Height(v); gotH != sz.h {
				t.Fatalf("tab %d at %dx%d: expected lipgloss.Height=%d, got %d", tabKey, sz.w, sz.h, sz.h, gotH)
			}
		}
	}

	// Restore 136x40 and verify 4 Renaissance Quant Lab modes
	_, _ = app.Update(tea.WindowSizeMsg{Width: 136, Height: 40})
	sendKeyAndExec(app, "4")
	for _, expected := range []string{"Alpha & Significance Tearsheet", "Monthly Return Matrix", "2D Parameter Perturbation Surface", "Equal-Weight Multi-Asset Book"} {
		v := app.View()
		if !strings.Contains(v, expected) {
			t.Fatalf("expected %q in Quant Lab mode, got:\n%s", expected, v)
		}
		sendKeyAndExec(app, "v")
	}

	// Verify News <TOP> (6), Desk Mail <MSG> (7), Risk <RSK> (8), Blotter <OMS> (9)
	sendKeyAndExec(app, "6")
	if !strings.Contains(app.View(), "Bloomberg <TOP> Ranked Wire") {
		t.Fatalf("expected Bloomberg <TOP> Ranked Wire in tab 6")
	}
	sendKeyAndExec(app, "7")
	if !strings.Contains(app.View(), "Bloomberg <MSG> Desk Mail") {
		t.Fatalf("expected Bloomberg <MSG> Desk Mail in tab 7")
	}
	sendKeyAndExec(app, "8")
	if !strings.Contains(app.View(), "Marginal Covariance Risk Attribution") {
		t.Fatalf("expected Marginal Covariance Risk Attribution in tab 8")
	}
	sendKeyAndExec(app, "9")
	if !strings.Contains(app.View(), "Paper Order Blotter") {
		t.Fatalf("expected Paper Order Blotter in tab 9")
	}
}
