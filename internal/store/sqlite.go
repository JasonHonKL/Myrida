package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/shopspring/decimal"
	_ "modernc.org/sqlite"
)

const (
	SettingBaseCurrency  = "base_currency"
	SettingPollSeconds   = "poll_seconds"
	SettingWeightMode    = "weight_mode" // "net_worth" | "invested"
	SettingChartStyle    = "chart_style" // "braille" | "candle" | "arc"
	SettingTheme         = "theme"       // "tokyo_night" | "catppuccin" | "bloomberg" | "rose_pine" | "nord"
	SettingWatchlistSeed = "watchlist_seeded"
	SettingOnboarded     = "onboarded"
)

type Store struct {
	db   *sql.DB
	path string
}

// DefaultDBPath returns ~/.config/myrida/myrida.db on Unix/macOS (respecting XDG_CONFIG_HOME)
// and os.UserConfigDir()/myrida/myrida.db on Windows.
func DefaultDBPath() (string, error) {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "myrida", "myrida.db"), nil
	}
	if runtime.GOOS != "windows" {
		home, err := os.UserHomeDir()
		if err == nil && home != "" {
			return filepath.Join(home, ".config", "myrida", "myrida.db"), nil
		}
	}
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve config dir: %w", err)
	}
	return filepath.Join(cfgDir, "myrida", "myrida.db"), nil
}

func Open(dbPath string) (*Store, error) {
	if dbPath == "" {
		var err error
		dbPath, err = DefaultDBPath()
		if err != nil {
			return nil, err
		}
	}
	if dbPath != ":memory:" && !strings.HasPrefix(dbPath, "file::memory:") {
		dir := filepath.Dir(dbPath)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("create db directory %s: %w", dir, err)
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", dbPath, err)
	}
	// SQLite works cleanly and avoids SQLITE_BUSY locks with a single writer connection.
	db.SetMaxOpenConns(1)
	_, _ = db.Exec(`PRAGMA foreign_keys = ON`)

	s := &Store{db: db, path: dbPath}
	if err := s.initSchema(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Path() string {
	return s.path
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) initSchema() error {
	stmts := []string{
		`PRAGMA foreign_keys = ON;`,
		`PRAGMA journal_mode = WAL;`,
		`PRAGMA busy_timeout = 5000;`,
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS accounts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			type TEXT NOT NULL CHECK(type IN ('BANK', 'BROKER')),
			currency TEXT NOT NULL,
			cash_balance TEXT NOT NULL DEFAULT '0',
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS holdings (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			account_id INTEGER NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
			symbol TEXT NOT NULL,
			shares TEXT NOT NULL,
			avg_cost TEXT,
			updated_at TEXT NOT NULL,
			UNIQUE(account_id, symbol)
		);`,
		`CREATE TABLE IF NOT EXISTS quote_cache (
			symbol TEXT PRIMARY KEY,
			price TEXT NOT NULL,
			prev_close TEXT NOT NULL,
			currency TEXT NOT NULL,
			name TEXT NOT NULL DEFAULT '',
			fetched_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS price_history (
			symbol TEXT NOT NULL,
			date TEXT NOT NULL,
			open_price REAL NOT NULL DEFAULT 0,
			high_price REAL NOT NULL DEFAULT 0,
			low_price REAL NOT NULL DEFAULT 0,
			close_price TEXT NOT NULL,
			volume REAL NOT NULL DEFAULT 0,
			PRIMARY KEY(symbol, date)
		);`,
		`CREATE TABLE IF NOT EXISTS net_worth_snapshots (
			date TEXT NOT NULL,
			base_currency TEXT NOT NULL,
			total_net_worth TEXT NOT NULL,
			total_cash TEXT NOT NULL,
			total_invested TEXT NOT NULL,
			payload_json TEXT NOT NULL DEFAULT '{}',
			PRIMARY KEY(date, base_currency)
		);`,
		`CREATE TABLE IF NOT EXISTS watchlist (
			symbol TEXT PRIMARY KEY,
			name TEXT NOT NULL DEFAULT '',
			added_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS quant_strategies (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			description TEXT NOT NULL DEFAULT '',
			entry_rule TEXT NOT NULL,
			exit_rule TEXT NOT NULL,
			stop_loss_pct REAL NOT NULL DEFAULT 0,
			take_profit_pct REAL NOT NULL DEFAULT 0,
			fee_bps REAL NOT NULL DEFAULT 5,
			initial_capital REAL NOT NULL DEFAULT 10000,
			is_builtin INTEGER NOT NULL DEFAULT 0,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS paper_orders (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			account_id INTEGER NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
			symbol TEXT NOT NULL,
			side TEXT NOT NULL CHECK(side IN ('BUY', 'SELL', 'SHORT', 'COVER')),
			order_type TEXT NOT NULL CHECK(order_type IN ('MARKET', 'LIMIT')),
			quantity TEXT NOT NULL,
			limit_price TEXT,
			status TEXT NOT NULL,
			filled_qty TEXT NOT NULL DEFAULT '0',
			avg_fill_price TEXT,
			strategy TEXT NOT NULL DEFAULT 'Manual',
			fees TEXT NOT NULL DEFAULT '0',
			realized_pnl TEXT NOT NULL DEFAULT '0',
			notes TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS paper_order_events (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			order_id INTEGER NOT NULL REFERENCES paper_orders(id) ON DELETE CASCADE,
			event_type TEXT NOT NULL,
			message TEXT NOT NULL DEFAULT '',
			price TEXT,
			quantity TEXT,
			created_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS paper_ledger (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			account_id INTEGER NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
			symbol TEXT NOT NULL DEFAULT '',
			entry_type TEXT NOT NULL,
			amount TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_paper_ledger_created ON paper_ledger(id DESC);`,
		`CREATE TABLE IF NOT EXISTS monitor_layouts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			config_json TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS price_alerts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			symbol TEXT NOT NULL,
			condition TEXT NOT NULL CHECK(condition IN ('ABOVE', 'BELOW')),
			target_price TEXT NOT NULL,
			note TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'ARMED' CHECK(status IN ('ARMED', 'TRIGGERED', 'DISABLED')),
			created_at TEXT NOT NULL,
			triggered_at TEXT,
			triggered_price TEXT
		);`,
		`CREATE INDEX IF NOT EXISTS idx_price_alerts_status ON price_alerts(status, id DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_paper_orders_status ON paper_orders(status, id DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_paper_order_events_order ON paper_order_events(order_id, id);`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("init schema: %w", err)
		}
	}

	if err := s.migratePaperOrders(); err != nil {
		return fmt.Errorf("migrate paper orders: %w", err)
	}

	// Backward-compatible migration for v1 price_history tables lacking OHLCV columns.
	for _, alter := range []string{
		`ALTER TABLE price_history ADD COLUMN open_price REAL NOT NULL DEFAULT 0`,
		`ALTER TABLE price_history ADD COLUMN high_price REAL NOT NULL DEFAULT 0`,
		`ALTER TABLE price_history ADD COLUMN low_price REAL NOT NULL DEFAULT 0`,
		`ALTER TABLE price_history ADD COLUMN volume REAL NOT NULL DEFAULT 0`,
	} {
		_, _ = s.db.Exec(alter)
	}

	// Ensure default settings exist.
	defaults := map[string]string{
		SettingBaseCurrency: "USD",
		SettingPollSeconds:  "60",
		SettingWeightMode:   "net_worth",
		SettingChartStyle:   "braille",
		SettingTheme:        "tokyo_night",
	}
	for k, v := range defaults {
		if _, err := s.db.Exec(`INSERT OR IGNORE INTO settings (key, value) VALUES (?, ?)`, k, v); err != nil {
			return fmt.Errorf("seed setting %s: %w", k, err)
		}
	}

	// Seed default watchlist once so Discover ★ Watchlist is immediately useful.
	if seeded, _ := s.GetSetting(SettingWatchlistSeed, "0"); seeded != "1" {
		nowStr := time.Now().UTC().Format(time.RFC3339)
		for _, item := range []struct{ sym, name string }{
			{"NVDA", "NVIDIA Corporation"},
			{"VOO", "Vanguard S&P 500 ETF"},
			{"QQQ", "Invesco QQQ Nasdaq-100 ETF"},
			{"AAPL", "Apple Inc."},
			{"MSFT", "Microsoft Corporation"},
			{"GLD", "SPDR Gold Shares ETF"},
		} {
			_, _ = s.db.Exec(`INSERT OR IGNORE INTO watchlist (symbol, name, added_at) VALUES (?, ?, ?)`, item.sym, item.name, nowStr)
		}
		_ = s.SetSetting(SettingWatchlistSeed, "1")
	}

	// Seed built-in editable quant strategies.
	nowStr := time.Now().UTC().Format(time.RFC3339)
	for _, st := range domain.DefaultQuantStrategies() {
		_, _ = s.db.Exec(`
			INSERT OR IGNORE INTO quant_strategies
			(name, description, entry_rule, exit_rule, stop_loss_pct, take_profit_pct, fee_bps, initial_capital, is_builtin, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1, ?)
		`, st.Name, st.Description, st.EntryRule, st.ExitRule, st.StopLossPct, st.TakeProfitPct, st.FeeBps, st.InitialCapital, nowStr)
	}
	return nil
}

func (s *Store) GetSetting(key, fallback string) (string, error) {
	var val string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return fallback, nil
	}
	if err != nil {
		return fallback, err
	}
	return val, nil
}

func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(
		`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		key, value,
	)
	return err
}

func (s *Store) BaseCurrency() string {
	v, err := s.GetSetting(SettingBaseCurrency, "USD")
	if err != nil || strings.TrimSpace(v) == "" {
		return "USD"
	}
	return strings.ToUpper(strings.TrimSpace(v))
}

func (s *Store) SetBaseCurrency(code string) error {
	code = strings.ToUpper(strings.TrimSpace(code))
	if len(code) != 3 {
		return fmt.Errorf("currency must be a 3-letter ISO code (e.g. USD, EUR)")
	}
	return s.SetSetting(SettingBaseCurrency, code)
}

func (s *Store) CreateAccount(name string, acctType domain.AccountType, currency string, cashBalance decimal.Decimal) (domain.Account, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return domain.Account{}, errors.New("account name is required")
	}
	if acctType != domain.AccountBank && acctType != domain.AccountBroker {
		return domain.Account{}, fmt.Errorf("invalid account type: %s", acctType)
	}
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if len(currency) != 3 {
		return domain.Account{}, errors.New("currency must be a 3-letter ISO code")
	}
	if cashBalance.IsNegative() {
		return domain.Account{}, errors.New("cash balance cannot be negative")
	}
	now := time.Now().UTC()
	res, err := s.db.Exec(
		`INSERT INTO accounts (name, type, currency, cash_balance, updated_at) VALUES (?, ?, ?, ?, ?)`,
		name, string(acctType), currency, cashBalance.String(), now.Format(time.RFC3339),
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return domain.Account{}, fmt.Errorf("an account named %q already exists", name)
		}
		return domain.Account{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.Account{}, err
	}
	return domain.Account{
		ID:          id,
		Name:        name,
		Type:        acctType,
		Currency:    currency,
		CashBalance: cashBalance,
		UpdatedAt:   now,
	}, nil
}

func (s *Store) UpdateAccount(id int64, name, currency string, cashBalance decimal.Decimal) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("account name is required")
	}
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if len(currency) != 3 {
		return errors.New("currency must be a 3-letter ISO code")
	}
	if cashBalance.IsNegative() {
		return errors.New("cash balance cannot be negative")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.Exec(
		`UPDATE accounts SET name = ?, currency = ?, cash_balance = ?, updated_at = ? WHERE id = ?`,
		name, currency, cashBalance.String(), now, id,
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return fmt.Errorf("an account named %q already exists", name)
		}
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errors.New("account not found")
	}
	return nil
}

func (s *Store) DeleteAccount(id int64) error {
	_, err := s.db.Exec(`DELETE FROM accounts WHERE id = ?`, id)
	return err
}

func (s *Store) GetAccount(id int64) (domain.Account, error) {
	var a domain.Account
	var typStr, cashStr, updatedStr string
	err := s.db.QueryRow(
		`SELECT id, name, type, currency, cash_balance, updated_at FROM accounts WHERE id = ?`, id,
	).Scan(&a.ID, &a.Name, &typStr, &a.Currency, &cashStr, &updatedStr)
	if err != nil {
		return domain.Account{}, err
	}
	a.Type = domain.AccountType(typStr)
	a.CashBalance, _ = decimal.NewFromString(cashStr)
	a.UpdatedAt, _ = time.Parse(time.RFC3339, updatedStr)
	return a, nil
}

func (s *Store) ListAccounts() ([]domain.Account, error) {
	rows, err := s.db.Query(
		`SELECT id, name, type, currency, cash_balance, updated_at FROM accounts ORDER BY type ASC, name COLLATE NOCASE ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Account
	for rows.Next() {
		var a domain.Account
		var typStr, cashStr, updatedStr string
		if err := rows.Scan(&a.ID, &a.Name, &typStr, &a.Currency, &cashStr, &updatedStr); err != nil {
			return nil, err
		}
		a.Type = domain.AccountType(typStr)
		a.CashBalance, _ = decimal.NewFromString(cashStr)
		a.UpdatedAt, _ = time.Parse(time.RFC3339, updatedStr)
		out = append(out, a)
	}
	return out, rows.Err()
}

// AddOrMergeHolding adds a stock holding to a BROKER account. If the symbol already exists in
// that broker account, shares are added together and avg_cost is combined via weighted average
// (if both old and new have avg_cost) or updated.
func (s *Store) AddOrMergeHolding(accountID int64, symbol string, shares decimal.Decimal, avgCost *decimal.Decimal) (domain.Holding, error) {
	acct, err := s.GetAccount(accountID)
	if err != nil {
		return domain.Holding{}, fmt.Errorf("load account: %w", err)
	}
	if acct.Type != domain.AccountBroker {
		return domain.Holding{}, errors.New("stocks can only be added to BROKER accounts")
	}
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	if symbol == "" {
		return domain.Holding{}, errors.New("ticker symbol is required")
	}
	if !shares.IsPositive() {
		return domain.Holding{}, errors.New("shares must be greater than zero")
	}
	if avgCost != nil && avgCost.IsNegative() {
		return domain.Holding{}, errors.New("average cost cannot be negative")
	}

	existing, err := s.GetHoldingByAccountSymbol(accountID, symbol)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return domain.Holding{}, err
	}

	now := time.Now().UTC()
	if err == nil && existing.ID > 0 {
		totalShares := existing.Shares.Add(shares)
		var mergedCost *decimal.Decimal
		if existing.AvgCost != nil && avgCost != nil {
			totalCost := existing.Shares.Mul(*existing.AvgCost).Add(shares.Mul(*avgCost))
			weighted := totalCost.Div(totalShares)
			mergedCost = &weighted
		} else if avgCost != nil {
			cp := *avgCost
			mergedCost = &cp
		} else if existing.AvgCost != nil {
			cp := *existing.AvgCost
			mergedCost = &cp
		}
		if err := s.UpdateHolding(existing.ID, totalShares, mergedCost); err != nil {
			return domain.Holding{}, err
		}
		return domain.Holding{
			ID:        existing.ID,
			AccountID: accountID,
			Symbol:    symbol,
			Shares:    totalShares,
			AvgCost:   mergedCost,
			UpdatedAt: now,
		}, nil
	}

	var costSQL sql.NullString
	if avgCost != nil {
		costSQL = sql.NullString{String: avgCost.String(), Valid: true}
	}
	res, err := s.db.Exec(
		`INSERT INTO holdings (account_id, symbol, shares, avg_cost, updated_at) VALUES (?, ?, ?, ?, ?)`,
		accountID, symbol, shares.String(), costSQL, now.Format(time.RFC3339),
	)
	if err != nil {
		return domain.Holding{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.Holding{}, err
	}
	return domain.Holding{
		ID:        id,
		AccountID: accountID,
		Symbol:    symbol,
		Shares:    shares,
		AvgCost:   avgCost,
		UpdatedAt: now,
	}, nil
}

func (s *Store) UpdateHolding(id int64, shares decimal.Decimal, avgCost *decimal.Decimal) error {
	if !shares.IsPositive() {
		return errors.New("shares must be greater than zero")
	}
	if avgCost != nil && avgCost.IsNegative() {
		return errors.New("average cost cannot be negative")
	}
	var costSQL sql.NullString
	if avgCost != nil {
		costSQL = sql.NullString{String: avgCost.String(), Valid: true}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.Exec(
		`UPDATE holdings SET shares = ?, avg_cost = ?, updated_at = ? WHERE id = ?`,
		shares.String(), costSQL, now, id,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errors.New("holding not found")
	}
	return nil
}

func (s *Store) DeleteHolding(id int64) error {
	_, err := s.db.Exec(`DELETE FROM holdings WHERE id = ?`, id)
	return err
}

func (s *Store) DeleteHoldingsBySymbol(symbol string) error {
	_, err := s.db.Exec(`DELETE FROM holdings WHERE symbol = ?`, strings.ToUpper(strings.TrimSpace(symbol)))
	return err
}

func (s *Store) GetHolding(id int64) (domain.Holding, error) {
	var h domain.Holding
	var sharesStr, updatedStr string
	var costNull sql.NullString
	err := s.db.QueryRow(
		`SELECT id, account_id, symbol, shares, avg_cost, updated_at FROM holdings WHERE id = ?`, id,
	).Scan(&h.ID, &h.AccountID, &h.Symbol, &sharesStr, &costNull, &updatedStr)
	if err != nil {
		return domain.Holding{}, err
	}
	h.Shares, _ = decimal.NewFromString(sharesStr)
	if costNull.Valid && costNull.String != "" {
		c, err := decimal.NewFromString(costNull.String)
		if err == nil {
			h.AvgCost = &c
		}
	}
	h.UpdatedAt, _ = time.Parse(time.RFC3339, updatedStr)
	return h, nil
}

func (s *Store) GetHoldingByAccountSymbol(accountID int64, symbol string) (domain.Holding, error) {
	var h domain.Holding
	var sharesStr, updatedStr string
	var costNull sql.NullString
	err := s.db.QueryRow(
		`SELECT id, account_id, symbol, shares, avg_cost, updated_at FROM holdings WHERE account_id = ? AND symbol = ?`,
		accountID, strings.ToUpper(strings.TrimSpace(symbol)),
	).Scan(&h.ID, &h.AccountID, &h.Symbol, &sharesStr, &costNull, &updatedStr)
	if err != nil {
		return domain.Holding{}, err
	}
	h.Shares, _ = decimal.NewFromString(sharesStr)
	if costNull.Valid && costNull.String != "" {
		c, err := decimal.NewFromString(costNull.String)
		if err == nil {
			h.AvgCost = &c
		}
	}
	h.UpdatedAt, _ = time.Parse(time.RFC3339, updatedStr)
	return h, nil
}

func (s *Store) ListHoldings() ([]domain.Holding, error) {
	rows, err := s.db.Query(
		`SELECT id, account_id, symbol, shares, avg_cost, updated_at FROM holdings ORDER BY symbol ASC, account_id ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Holding
	for rows.Next() {
		var h domain.Holding
		var sharesStr, updatedStr string
		var costNull sql.NullString
		if err := rows.Scan(&h.ID, &h.AccountID, &h.Symbol, &sharesStr, &costNull, &updatedStr); err != nil {
			return nil, err
		}
		h.Shares, _ = decimal.NewFromString(sharesStr)
		if costNull.Valid && costNull.String != "" {
			if c, err := decimal.NewFromString(costNull.String); err == nil {
				h.AvgCost = &c
			}
		}
		h.UpdatedAt, _ = time.Parse(time.RFC3339, updatedStr)
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *Store) UpsertQuotes(ctx context.Context, quotes []domain.Quote) error {
	if len(quotes) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO quote_cache (symbol, price, prev_close, currency, name, fetched_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(symbol) DO UPDATE SET
			price = excluded.price,
			prev_close = excluded.prev_close,
			currency = excluded.currency,
			name = CASE WHEN excluded.name != '' THEN excluded.name ELSE quote_cache.name END,
			fetched_at = excluded.fetched_at
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, q := range quotes {
		sym := strings.ToUpper(strings.TrimSpace(q.Symbol))
		if sym == "" || !q.Price.IsPositive() {
			continue
		}
		prev := q.PrevClose
		if !prev.IsPositive() {
			prev = q.Price
		}
		ccy := strings.ToUpper(strings.TrimSpace(q.Currency))
		if ccy == "" {
			ccy = "USD"
		}
		ts := q.FetchedAt
		if ts.IsZero() {
			ts = time.Now().UTC()
		}
		if _, err := stmt.ExecContext(ctx, sym, q.Price.String(), prev.String(), ccy, q.Name, ts.UTC().Format(time.RFC3339)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) GetQuotesMap() (map[string]domain.Quote, error) {
	rows, err := s.db.Query(`SELECT symbol, price, prev_close, currency, name, fetched_at FROM quote_cache`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]domain.Quote)
	for rows.Next() {
		var q domain.Quote
		var pStr, prevStr, tsStr string
		if err := rows.Scan(&q.Symbol, &pStr, &prevStr, &q.Currency, &q.Name, &tsStr); err != nil {
			return nil, err
		}
		q.Price, _ = decimal.NewFromString(pStr)
		q.PrevClose, _ = decimal.NewFromString(prevStr)
		q.FetchedAt, _ = time.Parse(time.RFC3339, tsStr)
		out[q.Symbol] = q
	}
	return out, rows.Err()
}

func (s *Store) UpsertPriceHistory(ctx context.Context, points []domain.HistoricalPrice) error {
	if len(points) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO price_history (symbol, date, open_price, high_price, low_price, close_price, volume)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(symbol, date) DO UPDATE SET
			open_price = CASE WHEN excluded.open_price > 0 THEN excluded.open_price ELSE price_history.open_price END,
			high_price = CASE WHEN excluded.high_price > 0 THEN excluded.high_price ELSE price_history.high_price END,
			low_price = CASE WHEN excluded.low_price > 0 THEN excluded.low_price ELSE price_history.low_price END,
			close_price = excluded.close_price,
			volume = CASE WHEN excluded.volume > 0 THEN excluded.volume ELSE price_history.volume END
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, p := range points {
		sym := strings.ToUpper(strings.TrimSpace(p.Symbol))
		if sym == "" || p.Date == "" || !p.ClosePrice.IsPositive() {
			continue
		}
		cls, _ := p.ClosePrice.Float64()
		op := p.OpenPrice
		if op <= 0 {
			op = cls
		}
		hi := p.HighPrice
		if hi <= 0 {
			hi = cls
		}
		lo := p.LowPrice
		if lo <= 0 {
			lo = cls
		}
		if _, err := stmt.ExecContext(ctx, sym, p.Date, op, hi, lo, p.ClosePrice.String(), p.Volume); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) GetOHLCVBars(symbol, minDate string) ([]domain.OHLCVBar, error) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	query := `SELECT date, open_price, high_price, low_price, close_price, volume FROM price_history WHERE symbol = ?`
	args := []any{sym}
	if minDate != "" {
		query += ` AND date >= ?`
		args = append(args, minDate)
	}
	query += ` ORDER BY date ASC`

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var bars []domain.OHLCVBar
	for rows.Next() {
		var b domain.OHLCVBar
		var clsStr string
		if err := rows.Scan(&b.Date, &b.Open, &b.High, &b.Low, &clsStr, &b.Volume); err != nil {
			return nil, err
		}
		clsDec, err := decimal.NewFromString(clsStr)
		if err != nil {
			continue
		}
		b.Close, _ = clsDec.Float64()
		if b.Close <= 0 {
			continue
		}
		if b.Open <= 0 {
			b.Open = b.Close
		}
		if b.High <= 0 {
			b.High = b.Close
		}
		if b.Low <= 0 {
			b.Low = b.Close
		}
		b.Time, _ = time.Parse("2006-01-02", b.Date)
		bars = append(bars, b)
	}
	return bars, rows.Err()
}

func (s *Store) GetOHLCVMap(symbols []string, minDate string) (map[string][]domain.OHLCVBar, error) {
	out := make(map[string][]domain.OHLCVBar, len(symbols))
	if len(symbols) == 0 {
		return out, nil
	}
	placeholders := make([]string, len(symbols))
	args := make([]any, 0, len(symbols)+1)
	for i, sym := range symbols {
		placeholders[i] = "?"
		args = append(args, strings.ToUpper(strings.TrimSpace(sym)))
	}
	query := fmt.Sprintf(
		`SELECT symbol, date, open_price, high_price, low_price, close_price, volume FROM price_history WHERE symbol IN (%s)`,
		strings.Join(placeholders, ","),
	)
	if minDate != "" {
		query += ` AND date >= ?`
		args = append(args, minDate)
	}
	query += ` ORDER BY symbol ASC, date ASC`

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var sym, clsStr string
		var b domain.OHLCVBar
		if err := rows.Scan(&sym, &b.Date, &b.Open, &b.High, &b.Low, &clsStr, &b.Volume); err != nil {
			return nil, err
		}
		clsDec, err := decimal.NewFromString(clsStr)
		if err != nil {
			continue
		}
		b.Close, _ = clsDec.Float64()
		if b.Close <= 0 {
			continue
		}
		if b.Open <= 0 {
			b.Open = b.Close
		}
		if b.High <= 0 {
			b.High = b.Close
		}
		if b.Low <= 0 {
			b.Low = b.Close
		}
		b.Time, _ = time.Parse("2006-01-02", b.Date)
		out[sym] = append(out[sym], b)
	}
	return out, rows.Err()
}

// Watchlist CRUD

func (s *Store) ToggleWatchlist(symbol, name string) (bool, error) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	if sym == "" {
		return false, errors.New("symbol is required")
	}
	var exists int
	err := s.db.QueryRow(`SELECT 1 FROM watchlist WHERE symbol = ?`, sym).Scan(&exists)
	if err == nil && exists == 1 {
		_, err := s.db.Exec(`DELETE FROM watchlist WHERE symbol = ?`, sym)
		return false, err
	}
	_, err = s.db.Exec(
		`INSERT INTO watchlist (symbol, name, added_at) VALUES (?, ?, ?)`,
		sym, strings.TrimSpace(name), time.Now().UTC().Format(time.RFC3339),
	)
	return true, err
}

func (s *Store) ListWatchlistMap() (map[string]domain.WatchlistItem, error) {
	rows, err := s.db.Query(`SELECT symbol, name, added_at FROM watchlist ORDER BY symbol ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]domain.WatchlistItem)
	for rows.Next() {
		var w domain.WatchlistItem
		var ts string
		if err := rows.Scan(&w.Symbol, &w.Name, &ts); err != nil {
			return nil, err
		}
		w.AddedAt, _ = time.Parse(time.RFC3339, ts)
		out[w.Symbol] = w
	}
	return out, rows.Err()
}

// QuantStrategy CRUD

func (s *Store) ListStrategies() ([]domain.QuantStrategy, error) {
	rows, err := s.db.Query(`
		SELECT id, name, description, entry_rule, exit_rule, stop_loss_pct, take_profit_pct, fee_bps, initial_capital, is_builtin
		FROM quant_strategies
		ORDER BY is_builtin ASC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.QuantStrategy
	for rows.Next() {
		var st domain.QuantStrategy
		var builtin int
		if err := rows.Scan(
			&st.ID, &st.Name, &st.Description, &st.EntryRule, &st.ExitRule,
			&st.StopLossPct, &st.TakeProfitPct, &st.FeeBps, &st.InitialCapital, &builtin,
		); err != nil {
			return nil, err
		}
		st.IsBuiltin = builtin == 1
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *Store) SaveStrategy(st domain.QuantStrategy) (domain.QuantStrategy, error) {
	st.Name = strings.TrimSpace(st.Name)
	st.EntryRule = strings.TrimSpace(st.EntryRule)
	st.ExitRule = strings.TrimSpace(st.ExitRule)
	if st.Name == "" {
		return st, errors.New("strategy name is required")
	}
	if st.EntryRule == "" || st.ExitRule == "" {
		return st, errors.New("both entry rule and exit rule are required")
	}
	if st.InitialCapital <= 0 {
		st.InitialCapital = 10000
	}
	if st.FeeBps < 0 {
		st.FeeBps = 0
	}
	nowStr := time.Now().UTC().Format(time.RFC3339)

	if st.ID > 0 {
		_, err := s.db.Exec(`
			UPDATE quant_strategies
			SET name = ?, description = ?, entry_rule = ?, exit_rule = ?,
			    stop_loss_pct = ?, take_profit_pct = ?, fee_bps = ?, initial_capital = ?, updated_at = ?
			WHERE id = ?
		`, st.Name, st.Description, st.EntryRule, st.ExitRule, st.StopLossPct, st.TakeProfitPct, st.FeeBps, st.InitialCapital, nowStr, st.ID)
		if err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "unique") {
				return st, fmt.Errorf("a strategy named %q already exists", st.Name)
			}
			return st, err
		}
		return st, nil
	}

	res, err := s.db.Exec(`
		INSERT INTO quant_strategies
		(name, description, entry_rule, exit_rule, stop_loss_pct, take_profit_pct, fee_bps, initial_capital, is_builtin, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, ?)
	`, st.Name, st.Description, st.EntryRule, st.ExitRule, st.StopLossPct, st.TakeProfitPct, st.FeeBps, st.InitialCapital, nowStr)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return st, fmt.Errorf("a strategy named %q already exists", st.Name)
		}
		return st, err
	}
	st.ID, _ = res.LastInsertId()
	st.IsBuiltin = false
	return st, nil
}

func (s *Store) DeleteStrategy(id int64) error {
	_, err := s.db.Exec(`DELETE FROM quant_strategies WHERE id = ?`, id)
	return err
}

// GetPriceHistoryMap returns symbol -> (YYYY-MM-DD -> ClosePrice) for all requested symbols since minDate.
func (s *Store) GetPriceHistoryMap(symbols []string, minDate string) (map[string]map[string]decimal.Decimal, error) {
	out := make(map[string]map[string]decimal.Decimal)
	if len(symbols) == 0 {
		return out, nil
	}
	placeholders := make([]string, len(symbols))
	args := make([]any, 0, len(symbols)+1)
	for i, sym := range symbols {
		placeholders[i] = "?"
		args = append(args, strings.ToUpper(strings.TrimSpace(sym)))
	}
	query := fmt.Sprintf(
		`SELECT symbol, date, close_price FROM price_history WHERE symbol IN (%s)`,
		strings.Join(placeholders, ","),
	)
	if minDate != "" {
		query += ` AND date >= ?`
		args = append(args, minDate)
	}
	query += ` ORDER BY date ASC`

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var sym, dateStr, priceStr string
		if err := rows.Scan(&sym, &dateStr, &priceStr); err != nil {
			return nil, err
		}
		p, err := decimal.NewFromString(priceStr)
		if err != nil {
			continue
		}
		if out[sym] == nil {
			out[sym] = make(map[string]decimal.Decimal)
		}
		out[sym][dateStr] = p
	}
	return out, rows.Err()
}

func (s *Store) UpsertSnapshot(snap domain.NetWorthSnapshot) error {
	if snap.Date == "" || snap.BaseCurrency == "" {
		return errors.New("snapshot date and base currency are required")
	}
	payload := snap.PayloadJSON
	if payload == "" {
		payload = "{}"
	}
	_, err := s.db.Exec(`
		INSERT INTO net_worth_snapshots (date, base_currency, total_net_worth, total_cash, total_invested, payload_json)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(date, base_currency) DO UPDATE SET
			total_net_worth = excluded.total_net_worth,
			total_cash = excluded.total_cash,
			total_invested = excluded.total_invested,
			payload_json = excluded.payload_json
	`,
		snap.Date,
		strings.ToUpper(strings.TrimSpace(snap.BaseCurrency)),
		snap.TotalNetWorth.String(),
		snap.TotalCash.String(),
		snap.TotalInvested.String(),
		payload,
	)
	return err
}

func (s *Store) ListSnapshots(baseCurrency string) ([]domain.NetWorthSnapshot, error) {
	rows, err := s.db.Query(
		`SELECT date, base_currency, total_net_worth, total_cash, total_invested, payload_json
		 FROM net_worth_snapshots
		 WHERE base_currency = ?
		 ORDER BY date ASC`,
		strings.ToUpper(strings.TrimSpace(baseCurrency)),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.NetWorthSnapshot
	for rows.Next() {
		var snap domain.NetWorthSnapshot
		var nwStr, cashStr, invStr string
		if err := rows.Scan(&snap.Date, &snap.BaseCurrency, &nwStr, &cashStr, &invStr, &snap.PayloadJSON); err != nil {
			return nil, err
		}
		snap.TotalNetWorth, _ = decimal.NewFromString(nwStr)
		snap.TotalCash, _ = decimal.NewFromString(cashStr)
		snap.TotalInvested, _ = decimal.NewFromString(invStr)
		out = append(out, snap)
	}
	return out, rows.Err()
}

func (s *Store) ResetPortfolioData() error {
	for _, stmt := range []string{
		`DELETE FROM paper_order_events`,
		`DELETE FROM paper_ledger`,
		`DELETE FROM paper_orders`,
		`DELETE FROM holdings`,
		`DELETE FROM accounts`,
		`DELETE FROM net_worth_snapshots`,
	} {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}
