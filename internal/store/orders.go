package store

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/shopspring/decimal"
)

func (s *Store) CreatePaperOrder(order domain.PaperOrder) (domain.PaperOrder, error) {
	now := time.Now().UTC()
	if order.CreatedAt.IsZero() {
		order.CreatedAt = now
	}
	order.UpdatedAt = now
	if order.FilledQty.IsZero() {
		order.FilledQty = decimal.Zero
	}
	limit := sql.NullString{}
	if order.LimitPrice != nil {
		limit = sql.NullString{String: order.LimitPrice.String(), Valid: true}
	}
	avgFill := sql.NullString{}
	if order.AvgFillPrice != nil {
		avgFill = sql.NullString{String: order.AvgFillPrice.String(), Valid: true}
	}
	if strings.TrimSpace(order.Strategy) == "" {
		order.Strategy = "Manual"
	}
	res, err := s.db.Exec(`
		INSERT INTO paper_orders
			(account_id, symbol, side, order_type, quantity, limit_price, status, filled_qty, avg_fill_price, strategy, fees, realized_pnl, notes, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		order.AccountID, strings.ToUpper(strings.TrimSpace(order.Symbol)), string(order.Side), string(order.OrderType),
		order.Quantity.String(), limit, string(order.Status), order.FilledQty.String(), avgFill,
		order.Strategy, order.Fees.String(), order.RealizedPnL.String(), order.Notes,
		order.CreatedAt.Format(time.RFC3339Nano), order.UpdatedAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return domain.PaperOrder{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.PaperOrder{}, err
	}
	order.ID = id
	return order, nil
}

func (s *Store) UpdatePaperOrderFill(id int64, status domain.OrderStatus, filledQty decimal.Decimal, avgFill *decimal.Decimal, fees, realizedPnL decimal.Decimal) error {
	avg := sql.NullString{}
	if avgFill != nil {
		avg = sql.NullString{String: avgFill.String(), Valid: true}
	}
	res, err := s.db.Exec(`
		UPDATE paper_orders SET status = ?, filled_qty = ?, avg_fill_price = ?, fees = ?, realized_pnl = ?, updated_at = ? WHERE id = ?`,
		string(status), filledQty.String(), avg, fees.String(), realizedPnL.String(), time.Now().UTC().Format(time.RFC3339Nano), id,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("paper order %d not found", id)
	}
	return nil
}

func (s *Store) UpdatePaperOrderExecution(id int64, status domain.OrderStatus, filledQty decimal.Decimal, avgFill *decimal.Decimal) error {
	avg := sql.NullString{}
	if avgFill != nil {
		avg = sql.NullString{String: avgFill.String(), Valid: true}
	}
	res, err := s.db.Exec(`
		UPDATE paper_orders SET status = ?, filled_qty = ?, avg_fill_price = ?, updated_at = ? WHERE id = ?`,
		string(status), filledQty.String(), avg, time.Now().UTC().Format(time.RFC3339Nano), id,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("paper order %d not found", id)
	}
	return nil
}

func (s *Store) AddPaperOrderEvent(event domain.PaperOrderEvent) (domain.PaperOrderEvent, error) {
	now := time.Now().UTC()
	if event.CreatedAt.IsZero() {
		event.CreatedAt = now
	}
	price := sql.NullString{}
	if event.Price != nil {
		price = sql.NullString{String: event.Price.String(), Valid: true}
	}
	qty := sql.NullString{}
	if event.Quantity != nil {
		qty = sql.NullString{String: event.Quantity.String(), Valid: true}
	}
	res, err := s.db.Exec(`
		INSERT INTO paper_order_events (order_id, event_type, message, price, quantity, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		event.OrderID, event.EventType, event.Message, price, qty, event.CreatedAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return domain.PaperOrderEvent{}, err
	}
	id, _ := res.LastInsertId()
	event.ID = id
	return event, nil
}

func (s *Store) GetPaperOrder(id int64) (domain.PaperOrder, error) {
	row := s.db.QueryRow(`
		SELECT o.id, o.account_id, a.name, o.symbol, o.side, o.order_type, o.quantity, o.limit_price,
		       o.status, o.filled_qty, o.avg_fill_price, o.strategy, o.fees, o.realized_pnl, o.notes, o.created_at, o.updated_at
		FROM paper_orders o JOIN accounts a ON a.id = o.account_id WHERE o.id = ?`, id)
	return scanPaperOrder(row)
}

func (s *Store) ListPaperOrders(limit int, status string) ([]domain.PaperOrder, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	query := `
		SELECT o.id, o.account_id, a.name, o.symbol, o.side, o.order_type, o.quantity, o.limit_price,
		       o.status, o.filled_qty, o.avg_fill_price, o.strategy, o.fees, o.realized_pnl, o.notes, o.created_at, o.updated_at
		FROM paper_orders o JOIN accounts a ON a.id = o.account_id`
	args := []any{}
	if strings.TrimSpace(status) != "" {
		query += ` WHERE o.status = ?`
		args = append(args, strings.ToUpper(strings.TrimSpace(status)))
	}
	query += ` ORDER BY o.id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.PaperOrder
	for rows.Next() {
		order, err := scanPaperOrder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, order)
	}
	return out, rows.Err()
}

func (s *Store) ListPaperOrderEvents(orderID int64) ([]domain.PaperOrderEvent, error) {
	rows, err := s.db.Query(`
		SELECT id, order_id, event_type, message, price, quantity, created_at
		FROM paper_order_events WHERE order_id = ? ORDER BY id ASC`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.PaperOrderEvent
	for rows.Next() {
		var event domain.PaperOrderEvent
		var price, qty sql.NullString
		var created string
		if err := rows.Scan(&event.ID, &event.OrderID, &event.EventType, &event.Message, &price, &qty, &created); err != nil {
			return nil, err
		}
		if price.Valid && price.String != "" {
			if value, err := decimal.NewFromString(price.String); err == nil {
				event.Price = &value
			}
		}
		if qty.Valid && qty.String != "" {
			if value, err := decimal.NewFromString(qty.String); err == nil {
				event.Quantity = &value
			}
		}
		event.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, event)
	}
	return out, rows.Err()
}

func (s *Store) LoadPaperOrderWithEvents(id int64) (domain.PaperOrder, error) {
	order, err := s.GetPaperOrder(id)
	if err != nil {
		return order, err
	}
	events, err := s.ListPaperOrderEvents(id)
	if err != nil {
		return order, err
	}
	order.Events = events
	return order, nil
}

func scanPaperOrder(scanner interface{ Scan(dest ...any) error }) (domain.PaperOrder, error) {
	var order domain.PaperOrder
	var side, orderType, status, quantity, filledQty, limit, avgFill, fees, realized sql.NullString
	var created, updated string
	if err := scanner.Scan(
		&order.ID, &order.AccountID, &order.AccountName, &order.Symbol, &side, &orderType,
		&quantity, &limit, &status, &filledQty, &avgFill, &order.Strategy, &fees, &realized, &order.Notes, &created, &updated,
	); err != nil {
		return order, err
	}
	order.Fees, _ = decimal.NewFromString(fees.String)
	if fees.String == "" {
		order.Fees = decimal.Zero
	}
	order.RealizedPnL, _ = decimal.NewFromString(realized.String)
	if realized.String == "" {
		order.RealizedPnL = decimal.Zero
	}
	if strings.TrimSpace(order.Strategy) == "" {
		order.Strategy = "Manual"
	}
	order.Side = domain.OrderSide(side.String)
	order.OrderType = domain.OrderType(orderType.String)
	order.Status = domain.OrderStatus(status.String)
	order.Quantity, _ = decimal.NewFromString(quantity.String)
	order.FilledQty, _ = decimal.NewFromString(filledQty.String)
	if limit.Valid && limit.String != "" {
		if value, err := decimal.NewFromString(limit.String); err == nil {
			order.LimitPrice = &value
		}
	}
	if avgFill.Valid && avgFill.String != "" {
		if value, err := decimal.NewFromString(avgFill.String); err == nil {
			order.AvgFillPrice = &value
		}
	}
	order.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	order.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	return order, nil
}

func (s *Store) OrderCount() (int, error) {
	var count int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM paper_orders`).Scan(&count)
	return count, err
}

func (s *Store) OrderEventCount() (int, error) {
	var count int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM paper_order_events`).Scan(&count)
	return count, err
}

func formatOrderID(id int64) string {
	return strconv.FormatInt(id, 10)
}
