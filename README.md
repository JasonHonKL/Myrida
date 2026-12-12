# Myrida

A local-first, **Client–Server Bloomberg-Style Personal Portfolio & Quant Strategy Workstation** for the terminal, built in **Go** with **Bubble Tea**, **ntcharts**, **shopspring/decimal**, and **SQLite**.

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
