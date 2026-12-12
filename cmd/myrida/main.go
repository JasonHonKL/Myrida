package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/JasonHonKL/Myrida/internal/client"
	"github.com/JasonHonKL/Myrida/internal/market"
	"github.com/JasonHonKL/Myrida/internal/server"
	"github.com/JasonHonKL/Myrida/internal/store"
	"github.com/JasonHonKL/Myrida/internal/tui"
	tea "github.com/charmbracelet/bubbletea"
)

var version = "0.4.0"

func main() {
	var (
		serverURL   string
		dbPath      string
		pollSeconds int
		noAutostart bool
		showVersion bool
		printDBPath bool
	)

	defaultServer := strings.TrimSpace(os.Getenv("MYRIDA_SERVER"))
	if defaultServer == "" {
		defaultServer = "http://127.0.0.1:7788"
	}

	flag.StringVar(&serverURL, "server", defaultServer, "myrida-server HTTP URL (or MYRIDA_SERVER env var)")
	flag.StringVar(&dbPath, "db", "", "Path to SQLite database when auto-starting local server")
	flag.IntVar(&pollSeconds, "poll", 0, "Auto-refresh interval in seconds when auto-starting local server (default: 60)")
	flag.BoolVar(&noAutostart, "no-autostart", false, "Require an external myrida-server daemon instead of auto-starting one locally")
	flag.BoolVar(&showVersion, "version", false, "Print Myrida client version and exit")
	flag.BoolVar(&printDBPath, "print-db-path", false, "Print resolved SQLite database path and exit")
	flag.Parse()

	if showVersion {
		fmt.Printf("myrida v%s\n", version)
		return
	}

	if printDBPath {
		resolved := dbPath
		if resolved == "" {
			var err error
			resolved, err = store.DefaultDBPath()
			if err != nil {
				fmt.Fprintf(os.Stderr, "error resolving db path: %v\n", err)
				os.Exit(1)
			}
		}
		fmt.Println(resolved)
		return
	}

	cl := client.New(serverURL)
	pingCtx, cancel := context.WithTimeout(context.Background(), 900*time.Millisecond)
	_, healthErr := cl.Health(pingCtx)
	cancel()

	var localSrv *server.Server
	var localStore *store.Store

	if healthErr == nil {
		cl.SetModeLabel("daemon " + cl.ModeLabel())
	} else {
		if noAutostart {
			fmt.Fprintf(os.Stderr, "cannot reach myrida-server at %s: %v\nStart it first with: ./myrida-server\n", serverURL, healthErr)
			os.Exit(1)
		}

		// Zero-friction auto-bootstrap: start embedded local server daemon automatically for seamless UX.
		st, err := store.Open(dbPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to open Myrida database: %v\n", err)
			os.Exit(1)
		}
		localStore = st

		if pollSeconds <= 0 {
			saved, _ := st.GetSetting(store.SettingPollSeconds, "60")
			if v, err := strconv.Atoi(saved); err == nil && v >= 15 {
				pollSeconds = v
			} else {
				pollSeconds = 60
			}
		} else {
			if pollSeconds < 15 {
				pollSeconds = 15
			}
			_ = st.SetSetting(store.SettingPollSeconds, strconv.Itoa(pollSeconds))
		}

		webDir := ""
		if info, err := os.Stat("web/dist"); err == nil && info.IsDir() {
			if abs, err := filepath.Abs("web/dist"); err == nil {
				webDir = abs
			}
		}

		srv := server.New(st, market.NewYahooProvider(nil), server.Config{
			Addr:         "127.0.0.1:7788",
			Version:      version,
			PollInterval: time.Duration(pollSeconds) * time.Second,
			WebDir:       webDir,
		})
		localSrv = srv

		// Try preferred port 127.0.0.1:7788 first (so sibling TUI windows can attach), then ephemeral port, then in-process HTTP handler.
		ln, lnErr := net.Listen("tcp", "127.0.0.1:7788")
		if lnErr != nil {
			ln, lnErr = net.Listen("tcp", "127.0.0.1:0")
		}
		if lnErr == nil {
			_ = srv.StartWithListener(ln)
			cl = client.New(srv.BaseURL())
			cl.SetModeLabel("local " + srv.Addr())
		} else {
			cl = client.NewHandlerClient(srv.Handler(), "embedded-server")
		}
	}

	defer func() {
		if localSrv != nil {
			ctx, c := context.WithTimeout(context.Background(), 2*time.Second)
			_ = localSrv.Shutdown(ctx)
			c()
		}
		if localStore != nil {
			_ = localStore.Close()
		}
	}()

	app := tui.NewAppModel(cl)
	p := tea.NewProgram(app, tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Myrida TUI error: %v\n", err)
		os.Exit(1)
	}
}
