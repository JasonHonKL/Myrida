package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

type OrderSide string

const (
	OrderBuy   OrderSide = "BUY"
	OrderSell  OrderSide = "SELL"
	OrderShort OrderSide = "SHORT"
	OrderCover OrderSide = "COVER"
)

type OrderType string

const (
	OrderMarket OrderType = "MARKET"
	OrderLimit  OrderType = "LIMIT"
)

type OrderStatus string

const (
	OrderOpen      OrderStatus = "OPEN"
	OrderFilled    OrderStatus = "FILLED"
	OrderCancelled OrderStatus = "CANCELLED"
	OrderRejected  OrderStatus = "REJECTED"
)

type PaperOrder struct {
	ID           int64             `json:"id"`
	AccountID    int64             `json:"account_id"`
	AccountName  string            `json:"account_name"`
	Symbol       string            `json:"symbol"`
	Side         OrderSide         `json:"side"`
	OrderType    OrderType         `json:"order_type"`
	Quantity     decimal.Decimal   `json:"quantity"`
	LimitPrice   *decimal.Decimal  `json:"limit_price"`
	Status       OrderStatus       `json:"status"`
	FilledQty    decimal.Decimal   `json:"filled_qty"`
	AvgFillPrice *decimal.Decimal  `json:"avg_fill_price"`
	Strategy     string            `json:"strategy"`
	Fees         decimal.Decimal   `json:"fees"`
	RealizedPnL  decimal.Decimal   `json:"realized_pnl"`
	Notes        string            `json:"notes"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
	Events       []PaperOrderEvent `json:"events,omitempty"`
}

type PaperOrderEvent struct {
	ID        int64            `json:"id"`
	OrderID   int64            `json:"order_id"`
	EventType string           `json:"event_type"`
	Message   string           `json:"message"`
	Price     *decimal.Decimal `json:"price"`
	Quantity  *decimal.Decimal `json:"quantity"`
	CreatedAt time.Time        `json:"created_at"`
}

// PaperLedgerEntry records cash movements that are not order fills: dividends,
// interest, fees and manual desk adjustments.
type PaperLedgerEntry struct {
	ID          int64           `json:"id"`
	AccountID   int64           `json:"account_id"`
	AccountName string          `json:"account_name"`
	Symbol      string          `json:"symbol"`
	EntryType   string          `json:"entry_type"`
	Amount      decimal.Decimal `json:"amount"`
	Description string          `json:"description"`
	CreatedAt   time.Time       `json:"created_at"`
}
