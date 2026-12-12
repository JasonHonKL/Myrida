package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/shopspring/decimal"
)

const paperOrdersSchema = `CREATE TABLE %s (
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
)`

// migratePaperOrders upgrades v1 long-only blotter tables in place. The side
// CHECK constraint cannot be altered by SQLite, so tables that predate short
// selling are rebuilt with the same ids preserved.
func (s *Store) migratePaperOrders() error {
	var tableSQL string
	err := s.db.QueryRow(`SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'paper_orders'`).Scan(&tableSQL)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !strings.Contains(strings.ToUpper(tableSQL), "SHORT") {
		if err := s.rebuildPaperOrders(); err != nil {
			return err
		}
	}
	columns := map[string]bool{}
	rows, err := s.db.Query(`PRAGMA table_info(paper_orders)`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var cid int
		var name, kind string
		var notNull, pk int
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &kind, &notNull, &defaultValue, &pk); err != nil {
			rows.Close()
			return err
		}
		columns[name] = true
	}
	rows.Close()
	for _, column := range []struct{ name, ddl string }{
		{"strategy", `ALTER TABLE paper_orders ADD COLUMN strategy TEXT NOT NULL DEFAULT 'Manual'`},
		{"fees", `ALTER TABLE paper_orders ADD COLUMN fees TEXT NOT NULL DEFAULT '0'`},
		{"realized_pnl", `ALTER TABLE paper_orders ADD COLUMN realized_pnl TEXT NOT NULL DEFAULT '0'`},
	} {
		if !columns[column.name] {
			if _, err := s.db.Exec(column.ddl); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) rebuildPaperOrders() error {
	if _, err := s.db.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
		return err
	}
	defer func() {
		_, _ = s.db.Exec(`PRAGMA foreign_keys = ON`)
	}()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	rollback := func(cause error) error {
		_ = tx.Rollback()
		return cause
	}
	if _, err := tx.Exec(fmt.Sprintf(paperOrdersSchema, "paper_orders_v2")); err != nil {
		return rollback(err)
	}
	if _, err := tx.Exec(`
		INSERT INTO paper_orders_v2
			(id, account_id, symbol, side, order_type, quantity, limit_price, status,
			 filled_qty, avg_fill_price, strategy, fees, realized_pnl, notes, created_at, updated_at)
		SELECT id, account_id, symbol, side, order_type, quantity, limit_price, status,
		       filled_qty, avg_fill_price, 'Manual', '0', '0', notes, created_at, updated_at
		FROM paper_orders`); err != nil {
		return rollback(err)
	}
	if _, err := tx.Exec(`DROP TABLE paper_orders`); err != nil {
		return rollback(err)
	}
	if _, err := tx.Exec(`ALTER TABLE paper_orders_v2 RENAME TO paper_orders`); err != nil {
		return rollback(err)
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_paper_orders_status ON paper_orders(status, id DESC)`); err != nil {
		return rollback(err)
	}
	return tx.Commit()
}

// SetHoldingPosition writes a signed position. Long positions are positive and
// short positions are negative; average cost is always stored positive.
func (s *Store) SetHoldingPosition(accountID int64, symbol string, shares decimal.Decimal, avgCost *decimal.Decimal) (domain.Holding, error) {
	acct, err := s.GetAccount(accountID)
	if err != nil {
		return domain.Holding{}, fmt.Errorf("load account: %w", err)
	}
	if acct.Type != domain.AccountBroker {
		return domain.Holding{}, errors.New("stock positions are only supported in BROKER accounts")
	}
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	if symbol == "" {
		return domain.Holding{}, errors.New("ticker symbol is required")
	}
	if avgCost != nil && avgCost.IsNegative() {
		return domain.Holding{}, errors.New("average cost cannot be negative")
	}
	if shares.IsZero() {
		existing, err := s.GetHoldingByAccountSymbol(accountID, symbol)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Holding{}, nil
		}
		if err != nil {
			return domain.Holding{}, err
		}
		return domain.Holding{}, s.DeleteHolding(existing.ID)
	}
	var costSQL sql.NullString
	if avgCost != nil {
		costSQL = sql.NullString{String: avgCost.String(), Valid: true}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = s.db.Exec(`
		INSERT INTO holdings (account_id, symbol, shares, avg_cost, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(account_id, symbol) DO UPDATE SET
			shares = excluded.shares,
			avg_cost = excluded.avg_cost,
			updated_at = excluded.updated_at`,
		accountID, symbol, shares.String(), costSQL, now,
	)
	if err != nil {
		return domain.Holding{}, err
	}
	return s.GetHoldingByAccountSymbol(accountID, symbol)
}

func (s *Store) AddPaperLedgerEntry(entry domain.PaperLedgerEntry) (domain.PaperLedgerEntry, error) {
	now := time.Now().UTC()
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = now
	}
	res, err := s.db.Exec(`
		INSERT INTO paper_ledger (account_id, symbol, entry_type, amount, description, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		entry.AccountID, strings.ToUpper(strings.TrimSpace(entry.Symbol)), strings.ToUpper(strings.TrimSpace(entry.EntryType)),
		entry.Amount.String(), entry.Description, entry.CreatedAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return domain.PaperLedgerEntry{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.PaperLedgerEntry{}, err
	}
	entry.ID = id
	return entry, nil
}

func (s *Store) ListPaperLedgerEntries(limit int) ([]domain.PaperLedgerEntry, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	rows, err := s.db.Query(`
		SELECT l.id, l.account_id, a.name, l.symbol, l.entry_type, l.amount, l.description, l.created_at
		FROM paper_ledger l JOIN accounts a ON a.id = l.account_id
		ORDER BY l.id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.PaperLedgerEntry, 0)
	for rows.Next() {
		var entry domain.PaperLedgerEntry
		var amount, created string
		if err := rows.Scan(&entry.ID, &entry.AccountID, &entry.AccountName, &entry.Symbol, &entry.EntryType, &amount, &entry.Description, &created); err != nil {
			return nil, err
		}
		entry.Amount, _ = decimal.NewFromString(amount)
		entry.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, entry)
	}
	return out, rows.Err()
}
