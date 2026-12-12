package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/JasonHonKL/Myrida/internal/market"
	"github.com/JasonHonKL/Myrida/internal/server"
	"github.com/JasonHonKL/Myrida/internal/store"
)

var version = "0.3.0"

func main() {
	var (
		addr        string
		dbPath      string
		pollSeconds int
		showVersion bool
	)

	flag.StringVar(&addr, "addr", "127.0.0.1:7788", "HTTP listen address for myrida-server")
	flag.StringVar(&dbPath, "db", "", "Path to SQLite database file (default: ~/.config/myrida/myrida.db)")
	flag.IntVar(&pollSeconds, "poll", 0, "Background market sync interval in seconds (default: 60)")
	flag.BoolVar(&showVersion, "version", false, "Print myrida-server version and exit")
	flag.Parse()

	if showVersion {
		fmt.Printf("myrida-server v%s\n", version)
		return
	}

	st, err := store.Open(dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to open Myrida database: %v\n", err)
		os.Exit(1)
	}
	defer st.Close()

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

	srv := server.New(st, market.NewYahooProvider(nil), server.Config{
		Addr:         addr,
		Version:      version,
		PollInterval: time.Duration(pollSeconds) * time.Second,
	})

	if err := srv.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "myrida-server failed to listen on %s: %v\n", addr, err)
		os.Exit(1)
	}

	log.Printf("myrida-server v%s listening on %s (db: %s)", version, srv.BaseURL(), st.Path())

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh

	log.Printf("shutting down myrida-server...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
