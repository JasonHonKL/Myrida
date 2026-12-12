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

// CreatePriceAlert validates and stores a new armed price alert.
func (s *Store) CreatePriceAlert(symbol string, condition domain.AlertCondition, target decimal.Decimal, note string) (domain.PriceAlert, error) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	if sym == "" {
		return domain.PriceAlert{}, errors.New("symbol is required")
	}
	if len(sym) > 24 {
		return domain.PriceAlert{}, errors.New("symbol must be at most 24 characters")
	}
	condition = domain.AlertCondition(strings.ToUpper(strings.TrimSpace(string(condition))))
	if condition != domain.AlertAbove && condition != domain.AlertBelow {
		return domain.PriceAlert{}, errors.New("condition must be ABOVE or BELOW")
	}
	if !target.IsPositive() {
		return domain.PriceAlert{}, errors.New("target price must be greater than zero")
	}
	note = strings.TrimSpace(note)
	if len(note) > 280 {
		return domain.PriceAlert{}, errors.New("note must be at most 280 characters")
	}

	now := time.Now().UTC()
	res, err := s.db.Exec(`
		INSERT INTO price_alerts (symbol, condition, target_price, note, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		sym, string(condition), target.String(), note, string(domain.AlertArmed), now.Format(time.RFC3339Nano),
	)
	if err != nil {
		return domain.PriceAlert{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.PriceAlert{}, err
	}
	return s.GetPriceAlert(id)
}

func (s *Store) GetPriceAlert(id int64) (domain.PriceAlert, error) {
	row := s.db.QueryRow(`
		SELECT id, symbol, condition, target_price, note, status, created_at, triggered_at, triggered_price
		FROM price_alerts WHERE id = ?`, id)
	return scanPriceAlert(row)
}

// ListPriceAlerts returns triggered alerts first, then armed alerts, then the
// rest, newest first inside each group.
func (s *Store) ListPriceAlerts() ([]domain.PriceAlert, error) {
	rows, err := s.db.Query(`
		SELECT id, symbol, condition, target_price, note, status, created_at, triggered_at, triggered_price
		FROM price_alerts
		ORDER BY CASE status WHEN 'TRIGGERED' THEN 0 WHEN 'ARMED' THEN 1 ELSE 2 END, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.PriceAlert, 0)
	for rows.Next() {
		alert, err := scanPriceAlert(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, alert)
	}
	return out, rows.Err()
}

// ListArmedAlertSymbols returns the distinct symbols that still need quote
// coverage from the background sync engine.
func (s *Store) ListArmedAlertSymbols() ([]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT symbol FROM price_alerts WHERE status = ?`, string(domain.AlertArmed))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var sym string
		if err := rows.Scan(&sym); err != nil {
			return nil, err
		}
		out = append(out, sym)
	}
	return out, rows.Err()
}

func (s *Store) DeletePriceAlert(id int64) error {
	res, err := s.db.Exec(`DELETE FROM price_alerts WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("price alert %d not found", id)
	}
	return nil
}

// RearmPriceAlert resets a triggered or disabled alert back to ARMED while
// keeping its original creation timestamp.
func (s *Store) RearmPriceAlert(id int64) (domain.PriceAlert, error) {
	res, err := s.db.Exec(`
		UPDATE price_alerts
		SET status = ?, triggered_at = NULL, triggered_price = NULL
		WHERE id = ?`, string(domain.AlertArmed), id)
	if err != nil {
		return domain.PriceAlert{}, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return domain.PriceAlert{}, fmt.Errorf("price alert %d not found", id)
	}
	return s.GetPriceAlert(id)
}

// EvaluatePriceAlerts checks every armed alert against the supplied quotes and
// persists the ones whose level has been reached. It returns the alerts that
// fired in this pass, which the SSE stream forwards to connected clients.
func (s *Store) EvaluatePriceAlerts(quotes map[string]domain.Quote) ([]domain.PriceAlert, error) {
	if len(quotes) == 0 {
		return nil, nil
	}
	armed, err := s.listArmedPriceAlerts()
	if err != nil {
		return nil, err
	}

	var fired []domain.PriceAlert
	for _, alert := range armed {
		quote, ok := quotes[alert.Symbol]
		if !ok || !quote.Price.IsPositive() {
			continue
		}
		met := (alert.Condition == domain.AlertAbove && quote.Price.GreaterThanOrEqual(alert.Target)) ||
			(alert.Condition == domain.AlertBelow && quote.Price.LessThanOrEqual(alert.Target))
		if !met {
			continue
		}
		now := time.Now().UTC()
		res, err := s.db.Exec(`
			UPDATE price_alerts SET status = ?, triggered_at = ?, triggered_price = ?
			WHERE id = ? AND status = ?`,
			string(domain.AlertTriggered), now.Format(time.RFC3339Nano), quote.Price.String(),
			alert.ID, string(domain.AlertArmed),
		)
		if err != nil {
			return fired, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			continue
		}
		alert.Status = domain.AlertTriggered
		alert.TriggeredAt = &now
		price := quote.Price
		alert.TriggeredPrice = &price
		fired = append(fired, alert)
	}
	return fired, nil
}

func (s *Store) listArmedPriceAlerts() ([]domain.PriceAlert, error) {
	rows, err := s.db.Query(`
		SELECT id, symbol, condition, target_price, note, status, created_at, triggered_at, triggered_price
		FROM price_alerts WHERE status = ? ORDER BY id ASC`, string(domain.AlertArmed))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.PriceAlert, 0)
	for rows.Next() {
		alert, err := scanPriceAlert(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, alert)
	}
	return out, rows.Err()
}

func scanPriceAlert(scanner interface{ Scan(dest ...any) error }) (domain.PriceAlert, error) {
	var alert domain.PriceAlert
	var condition, status, target, created string
	var triggeredAt, triggeredPrice sql.NullString
	if err := scanner.Scan(
		&alert.ID, &alert.Symbol, &condition, &target, &alert.Note, &status, &created, &triggeredAt, &triggeredPrice,
	); err != nil {
		return alert, err
	}
	alert.Condition = domain.AlertCondition(condition)
	alert.Status = domain.AlertStatus(status)
	alert.Target, _ = decimal.NewFromString(target)
	alert.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	if triggeredAt.Valid && triggeredAt.String != "" {
		if ts, err := time.Parse(time.RFC3339Nano, triggeredAt.String); err == nil {
			alert.TriggeredAt = &ts
		}
	}
	if triggeredPrice.Valid && triggeredPrice.String != "" {
		if value, err := decimal.NewFromString(triggeredPrice.String); err == nil {
			alert.TriggeredPrice = &value
		}
	}
	return alert, nil
}
