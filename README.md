# Myrida

A local-first, **Client–Server Bloomberg-Style Personal Portfolio & Quant Strategy Workstation** for the terminal, built in **Go** with **Bubble Tea**, **ntcharts**, **shopspring/decimal**, and **SQLite** — plus a **React + TypeScript web terminal** that talks to the same REST daemon.

---

## Web Terminal (React + TypeScript)

The TUI is no longer the only surface. `web/` contains a full browser terminal with the pieces the TUI was missing: a ranked **TOP news wire**, **DESK MAIL / MSG**, smoother charts, mouse-first tables, and keyboard-fast navigation.

- **Stack**: React 19, TypeScript, Vite, hand-built SVG charts (no chart dependency), CSS-variable themes.
- **Simple by default**: five essential workspaces — Overview, Portfolio, Discover, Quote and Risk — with an essentials-first Overview and a **Get started** checklist. A one-click **Pro** toggle in the top bar reveals Quant Lab, News, Mail, Agent, Monitor, function keys and the full analytics stack. The choice persists locally.
- **Workspaces**: Overview, Portfolio, Discover, Quant Lab, Quote `<DES>`, **News TOP**, **Desk Mail MSG**, Agent, Risk and Monitor.
- **News**: server-side aggregation from **CNBC, MarketWatch, Google News** with quality filtering, ticker tagging, caching, and a `TOP` ranking by source quality + recency.
- **Desk Mail**: generated live from the book, risk engine, strategy signals and wire — plus local compose drafts. It is not a real SMTP client and never sends mail.
- **Smoothness**: 45s silent workspace sync, stale-frame-safe rendering, ticker tape, command palette, optimistic actions, toasts, responsive tablet/mobile bottom nav.
- **Speed**: route-level code splitting with hover/focus prefetch, a canvas candlestick renderer (2 canvases instead of ~1,000 SVG nodes), deferred table filtering, gzip on every text/JSON/asset response, and an enforced bundle budget (`npm run budget`).
- **Deep links & history**: hash routes such as `#/quote/NVDA?range=1Y`, `#/quant?symbol=TSLA&range=2Y&strategy=1`, `#/discover?cat=AI%20%26%20Semis`; refresh and browser back/forward preserve the workspace.
- **Hardened & accessible**: WCAG AA muted palette (Lighthouse accessibility 100), keyboard-inspectable canvas charts, skip link, reduced-motion mode, CSP/XFO/nosniff/referrer/permissions headers, local-only CORS, and a valid `robots.txt`.
- **Desk Agent (`8`)**: a streaming research workspace backed by the **local OpenCode CLI** in **plan / read-only** mode. Myrida supplies the live book, risk, strategy, screener and wire context; OpenCode owns tools, permissions, session history and compaction. Session IDs persist, tool calls render as activity chips, and answers stream over SSE. The agent cannot edit files or place orders. Attached context is sent to the model provider configured in OpenCode.
- **Risk Cockpit (`9`)**: a Renaissance-style 252-day ex-ante risk workspace. Position-level marginal risk contribution, risk-budget dollars, per-asset vol/beta/correlation, OLS factor exposure (SPY/QQQ/TLT/GLD/IWM), 5 linear factor stress scenarios, pairwise correlation heatmap, worst-session tail table, liquidity/ADV days, risk effective-N and market internals (breadth, % above 20/50D, RSI, dispersion, average 1M).
- **Tiled Monitor (`F10`)**: a saved-layout monitor with positions, risk pulse, chart, alerts, news, factor P&L, **paper order blotter** and market internals. Panel visibility and 4/6/8/12-column spans are configurable; layouts are named and persisted in localStorage. A server-sent event feed streams live tape/positions/net-worth snapshots every five seconds without re-rendering on unchanged heartbeats.
- **Paper order blotter**: server-persisted SQLite orders with a full ticket (`MARKET`/`LIMIT`, buy/sell, account, quantity, limit, notes), validation, `OPEN / FILLED / CANCELLED / REJECTED` states, immediate marketable fills, working-limit auto-fill on quote updates, manual fill/cancel, immutable audit events (`CREATED / WORKING / FILLED / CANCELLED / REJECTED`), cash/holding mutation on fills, and CSV export including the audit trail.
- **Price alerts**: user-defined `ABOVE` / `BELOW` levels persisted in SQLite, evaluated on every market sync and immediately when the ticket is armed. Armed symbols are added to the background quote universe, triggered levels push an SSE `alert` event with a toast, and alerts stay visible until re-armed or deleted. The `<DES>` Alert ticket shows last price, distance to trigger, notes and trigger history; the Monitor alerts panel leads with triggered and nearest-armed levels. The TUI Quote workspace arms alerts with `!` and renders armed/triggered levels under Portfolio Exposure.
- **Factor P&L & CSV**: the day’s return is decomposed by long-horizon factor betas × today’s factor returns, with an explicit idiosyncratic residual. `GET /api/v1/export/risk.csv` downloads the complete risk report (attribution, factor exposure, factor P&L, stress, tail sessions).
- **Terminal chrome**: `F1`–`F10` function navigation, a bottom status line with link/stream state, workspace latency, sync time, position count, account scope and UTC clock, plus deep-linked hash routes and a route-aware browser history.
- **Impeccable pass**: installed the Impeccable design skill, ran its detector against the changed UI, and fixed every finding (no bounce easing, no decorative grid field, no side-tab stripe). Detector output is clean.
- **Themes**: Bloomberg Amber, Tokyo Night, Matrix Green, Nordic Ice, Rosé Pine (synced back to server settings).

```bash
# Production / single-origin (recommended)
cd web && npm install && npm run build   # also enforces the gzip bundle budget
cd ..
go build -o myrida-server ./cmd/myrida-server
./myrida-server --web web/dist
# open http://127.0.0.1:7788

# Dev mode (Vite HMR, proxies /api to 127.0.0.1:7788)
./myrida-server --addr 127.0.0.1:7788 &
cd web && npm run dev
# open http://127.0.0.1:5173
```

The daemon serves the built SPA at `/` when `--web` points at `web/dist`; API routes stay under `/api/v1/*`. CORS is enabled for local dev tooling. The TUI and web client share the same SQLite database and REST API.

**Keyboard**: in Simple mode `1`–`5` switch the essential workspaces; in Pro mode `1`–`9` and `0` match `F1`–`F10`. `/` or `⌘K` opens `<GO>`, `R` refreshes, `⌘↵` in the palette opens a backtest instead of `<DES>`, and `!` arms a price alert in the TUI Quote workspace.

**Live stream**: `GET /api/v1/stream` emits `snapshot`, `tick` and `alert` SSE events with tape, positions, net worth and day P&L; it is intentionally excluded from gzip.

**Paper orders**: `GET /api/v1/orders`, `POST /api/v1/orders`, `POST /api/v1/orders/{id}/fill`, `POST /api/v1/orders/{id}/cancel`, and `GET /api/v1/orders/export.csv`. Orders and audit events live in SQLite and survive server restarts. Fills update the local account cash and holdings; the ticket defaults to a BROKER account.

**Price alerts**: `GET /api/v1/alerts`, `POST /api/v1/alerts` with `{symbol, condition: "ABOVE"|"BELOW", target, note}`, `DELETE /api/v1/alerts/{id}`, and `POST /api/v1/alerts/{id}/rearm`. Alerts are stored in `price_alerts`, armed alert symbols join the background quote sync, and `GET /api/v1/workspace` returns `price_alerts` enriched with `last_price`. The trigger check is covered by `internal/store/alerts_test.go` and `internal/server/alerts_test.go`.

**Risk analytics**: the workspace response now includes `risk_analytics` (attribution, factor betas, correlation matrix, stress scenarios, tail days, factor P&L). The math lives in `internal/quant/analytics.go` and is covered by `internal/quant/analytics_test.go`.

**Agent API**: `GET /api/v1/agent/status` reports OpenCode availability. `POST /api/v1/agent/chat` takes `{session_id, message}` and streams OpenCode JSON events as SSE. The server runs `opencode run --format json --agent plan --session <id>`; it never shells out through a string, and sessions are serialized.

**News API**: `GET /api/v1/news?symbols=NVDA,SPY&limit=60&q=` returns the cached, filtered wire. See `internal/server/news.go`.

---

## Client–Server Architecture

Myrida is decoupled into a headless HTTP/JSON daemon (`myrida-server`) and a pure API-driven TUI client (`myrida`):

- **`myrida-server`** (`cmd/myrida-server`): Owns the SQLite database (`~/.config/myrida/myrida.db`), background Yahoo Finance market/FX/OHLCV sync engine, institutional portfolio risk engine (`Beta`, `VaR 95%`, `CVaR`, `HHI`), multi-factor stock screener, `<DES>` security analyzer, and walk-forward backtest engine over `/api/v1/*`.
- **`myrida`** (`cmd/myrida`): Pure HTTP REST TUI client with mouse support, SOTA themes, and zero direct database dependencies.
  - **Zero-Config Auto-Bootstrap**: Running `./myrida` automatically attaches to a running `myrida-server` at `127.0.0.1:7788`—or seamlessly boots a local server daemon automatically if none is running yet, so brand-new users never hit setup friction.
  - **Multi-Terminal / Remote Ready**: Start `./myrida-server --addr 127.0.0.1:7788` in the background (or on a remote box) and attach multiple `./myrida --server http://127.0.0.1:7788` workspaces simultaneously.

```bash
# Build both binaries
go build -o myrida-server ./cmd/myrida-server
go build -o myrida ./cmd/myrida

# Option A: Single-command zero-config launch (auto-starts local server if needed)
./myrida

# Option B: Dedicated daemon + multiple attached TUI clients
./myrida-server --addr 127.0.0.1:7788 &
./myrida --server http://127.0.0.1:7788
```

---

## First-Run Comfort & 5 Bloomberg Workspaces

On first launch with an empty database, Myrida opens an interactive **Welcome Launchpad**:
- **`[1]` Instant Tour — Load Sample Quant Portfolio**: Seeds 4 multi-currency Bank/Broker accounts (`IBKR Pro`, `Fidelity`, `Chase`, `HSBC HKD`) + 6 equities/ETFs + 1Y OHLCV history so every risk card, candlestick chart, and backtest is immediately interactive. (Clear anytime via `/reset`.)
- **`[2]` Guided 30-Second Setup**: 1-click presets for `IBKR`, `Fidelity`, `Schwab`, `Robinhood`, `Chase`, `HSBC`, and `Wise`.
- **`[3]` Explore Market Terminal First**: Jump straight to live market tape, stock recommendations, `<DES>` candlesticks, and DSL backtesting.

### Top Bar + Live Market Pulse Tape + 5 Workspaces (`1`–`5` or Mouse Click)

1. **`1` Overview** — Executive KPI cards, live benchmark tape (`SPY`, `QQQ`, `IWM`, `GLD`, `TLT`, `IBIT`), hybrid Net Worth Trajectory chart, allocation bar, and **Institutional Portfolio Risk** (`95% Daily VaR`, `CVaR / Expected Shortfall`, `Beta vs SPY`, `Ann. Vol`, `Sharpe`, `Top-3 Concentration`, `Effective Positions`, `Avg Pairwise Correlation`).
2. **`2` Portfolio** — Multi-currency Bank & Broker manager with 1-click presets (`a`), single-field quick cash update (`u`), live Yahoo fuzzy ticker autocomplete (`s`), inline sparklines, and 1-key `<DES>` (`Enter`/`i`) or Backtest (`b`) handoff.
3. **`3` Discover** — Multi-factor + active-DSL Quant Stock & ETF Screener across curated sectors (`Core ETFs`, `AI & Semis`, `Mega Cap`, `Macro & Rates`, `Finance & Health`, `Watchlist ★`) and live Yahoo search (`f`).
4. **`4` Quant Lab** — Author, server-validate, persist, and backtest custom boolean **Quant DSL** strategies (`n` / `e`) with zero-lookahead next-bar-open fills, `Stop Loss %`, `Take Profit %`, and `Fee bps`. Features **Dual Equity Curve (`Strategy` vs `Buy & Hold`)**, **Walk-Forward Out-of-Sample Sharpe (`70% IS / 30% OOS`)**, `Kelly Optimal %`, `Payoff Ratio`, `Expectancy`, `Ulcer Index`, `Max Drawdown`, and `E` CSV/JSON export.
5. **`5` Quote `<DES>`** — Bloomberg Security Deep-Dive Terminal with **OHLC Candlestick / Braille+SMA(20) / Arc** toggle (`g`), 52-week percentile gauge, `5D..1Y` performance ladder, technical regime matrix (`SMA 20/50/200`, `RSI(14)`, `MACD`, `Bollinger %B`, `ATR(14)`, `RVOL`), and a **Multi-Strategy Consensus Matrix** running all saved strategies simultaneously on the security.

---

## Bloomberg `<GO>` Omnibox (`/` or `:` or `Ctrl+K`)

Press `/` or `:` from anywhere and type a ticker or command:
- `NVDA` / `TSLA` / `SPY` → `NVDA <DES>` (Candlestick Deep-Dive), `NVDA <BT>` (Backtest), `NVDA <BUY>` (Add to Portfolio), `NVDA <★>` (Watchlist)
- `DEMO` / `RESET` / `EXPORT` / `THEME` → Instant portfolio tour, clean reset, CSV+JSON export, or SOTA theme switch (`Bloomberg Amber`, `Tokyo Night`, `Catppuccin Mocha`, `Rosé Pine`, `Nordic Frost`)

---

## Quant Strategy DSL Reference

```text
Entry: (rsi(14) < 35 and close > sma(150)) or cross_up(ema(12), ema(26))
Exit:  rsi(14) > 74 or cross_down(ema(12), ema(26))
```

Supported series & functions: `open`, `high`, `low`, `close`, `volume`, `sma(n)`, `ema(n)`, `vol_sma(n)`, `rsi(14)`, `roc(20)`, `std(20)`, `volatility(20)`, `atr(14)`, `bb_upper(20,2)`, `bb_mid(20)`, `bb_lower(20,2)`, `macd()`, `macd_signal()`, `macd_hist()`, `highest(20)`, `lowest(20)`, `prev_highest(20)`, `prev_lowest(10)`, `prev(x)`, `lag(x,n)`, `abs(x)`, `min(a,b)`, `max(a,b)`, `cross_up(a,b)`, `cross_down(a,b)`, `and`, `or`, `not`.
