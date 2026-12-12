package domain

import (
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

type AccountType string

const (
	AccountBank   AccountType = "BANK"
	AccountBroker AccountType = "BROKER"
)

type TimeRange string

const (
	Range1W  TimeRange = "1W"
	Range1M  TimeRange = "1M"
	Range1Y  TimeRange = "1Y"
	Range2Y  TimeRange = "2Y"
	Range5Y  TimeRange = "5Y"
	RangeAll TimeRange = "ALL"
)

var AllTimeRanges = []TimeRange{Range1W, Range1M, Range1Y, RangeAll}
var BacktestRanges = []TimeRange{Range1Y, Range2Y, Range5Y}

// SupportedCurrencies lists common ISO-4217 currencies out-of-the-box,
// while any valid 3-letter ISO code is supported by FX lookup.
var SupportedCurrencies = []string{
	"USD", "EUR", "GBP", "JPY", "CNY", "HKD",
	"CAD", "AUD", "SGD", "TWD", "CHF", "KRW",
}

var currencySymbols = map[string]string{
	"USD": "$",
	"EUR": "€",
	"GBP": "£",
	"JPY": "¥",
	"CNY": "¥",
	"HKD": "HK$",
	"CAD": "CA$",
	"AUD": "A$",
	"SGD": "S$",
	"TWD": "NT$",
	"CHF": "CHF ",
	"KRW": "₩",
}

func CurrencySymbol(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	if sym, ok := currencySymbols[code]; ok {
		return sym
	}
	if code == "" {
		return "$"
	}
	return code + " "
}

func CurrencyDecimals(code string) int32 {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "JPY", "KRW":
		return 0
	default:
		return 2
	}
}

type Account struct {
	ID          int64
	Name        string
	Type        AccountType
	Currency    string
	CashBalance decimal.Decimal
	UpdatedAt   time.Time
}

type Holding struct {
	ID        int64
	AccountID int64
	Symbol    string
	Shares    decimal.Decimal
	AvgCost   *decimal.Decimal // nil when average cost basis is omitted
	UpdatedAt time.Time
}

type Quote struct {
	Symbol    string
	Price     decimal.Decimal
	PrevClose decimal.Decimal
	Currency  string
	Name      string
	FetchedAt time.Time
}

type HistoricalPrice struct {
	Symbol     string
	Date       string // YYYY-MM-DD
	OpenPrice  float64
	HighPrice  float64
	LowPrice   float64
	ClosePrice decimal.Decimal
	Volume     float64
}

type OHLCVBar struct {
	Date   string
	Time   time.Time
	Open   float64
	High   float64
	Low    float64
	Close  float64
	Volume float64
}

type TickerMatch struct {
	Symbol   string
	Name     string
	Exchange string
	Type     string // EQUITY | ETF
	Category string
}

type WatchlistItem struct {
	Symbol  string
	Name    string
	AddedAt time.Time
}

type AlertCondition string

const (
	AlertAbove AlertCondition = "ABOVE"
	AlertBelow AlertCondition = "BELOW"
)

type AlertStatus string

const (
	AlertArmed     AlertStatus = "ARMED"
	AlertTriggered AlertStatus = "TRIGGERED"
	AlertDisabled  AlertStatus = "DISABLED"
)

// PriceAlert is a user-defined level alert. It is evaluated against the quote
// cache on every market sync and fires once when the condition is met.
// Triggered alerts stay visible until the user deletes or re-arms them.
type PriceAlert struct {
	ID             int64
	Symbol         string
	Condition      AlertCondition
	Target         decimal.Decimal
	Note           string
	Status         AlertStatus
	CreatedAt      time.Time
	TriggeredAt    *time.Time
	TriggeredPrice *decimal.Decimal
}

type QuantStrategy struct {
	ID             int64
	Name           string
	Description    string
	EntryRule      string
	ExitRule       string
	StopLossPct    float64 // 0 = disabled, e.g. 6.0 = 6% stop loss
	TakeProfitPct  float64 // 0 = disabled, e.g. 20.0 = 20% take profit
	FeeBps         float64 // commission + slippage per side in basis points, e.g. 5 = 0.05%
	InitialCapital float64 // default 10000
	IsBuiltin      bool
}

type NetWorthSnapshot struct {
	Date          string // YYYY-MM-DD
	BaseCurrency  string
	TotalNetWorth decimal.Decimal
	TotalCash     decimal.Decimal
	TotalInvested decimal.Decimal
	PayloadJSON   string
}

type AccountValuation struct {
	Account      Account
	CashBase     decimal.Decimal
	InvestedBase decimal.Decimal
	TotalBase    decimal.Decimal
	DayChange    decimal.Decimal
	WeightPct    decimal.Decimal // % of total net worth
}

type HoldingRow struct {
	HoldingID       int64  // >0 when scoped to a single broker holding; 0 when aggregated across multiple brokers
	AccountID       int64  // >0 when single account owns it
	AccountName     string // e.g., "IBKR" or "2 brokers"
	LotCount        int
	Symbol          string
	Name            string
	QuoteCurrency   string
	Shares          decimal.Decimal
	AvgCost         *decimal.Decimal // in quote currency; nil if unknown
	PartialCostInfo bool             // true if aggregated across multiple brokers and some lots lacked avg_cost
	LatestPrice     decimal.Decimal  // in quote currency
	HasQuote        bool
	ValueBase       decimal.Decimal
	DayChangeBase   decimal.Decimal
	DayChangePct    decimal.Decimal
	WeightNetWorth  decimal.Decimal  // % of total net worth (cash + stocks)
	WeightInvested  decimal.Decimal  // % of invested stocks
	UnrealizedPL    *decimal.Decimal // in base currency
	UnrealizedPLPct *decimal.Decimal
}

type PortfolioSummary struct {
	BaseCurrency     string
	FilterAccountID  int64 // 0 = All Accounts
	FilterName       string
	TotalNetWorth    decimal.Decimal
	TotalCash        decimal.Decimal
	TotalInvested    decimal.Decimal
	CashPct          decimal.Decimal
	InvestedPct      decimal.Decimal
	DayChangeBase    decimal.Decimal
	DayChangePct     decimal.Decimal
	TotalUnrealPL    *decimal.Decimal
	TotalUnrealPLPct *decimal.Decimal
	Accounts         []AccountValuation
	Holdings         []HoldingRow
	ScopedCashBase   decimal.Decimal
	ScopedTotalBase  decimal.Decimal
	LastQuoteTime    *time.Time
}

type HistoryPoint struct {
	Date      time.Time
	DateStr   string
	Value     decimal.Decimal
	Estimated bool // true if backfilled rather than recorded snapshot
}

type HistorySeries struct {
	Range             TimeRange
	Points            []HistoryPoint
	FirstSnapshotDate string // empty if none recorded yet
	HasEstimated      bool
	StartValue        decimal.Decimal
	EndValue          decimal.Decimal
	ChangeBase        decimal.Decimal
	ChangePct         decimal.Decimal
}

// FormatMoney formats an exact decimal amount in the target currency, respecting stealth/privacy mode.
func FormatMoney(amount decimal.Decimal, currency string, privacy bool) string {
	sym := CurrencySymbol(currency)
	if privacy {
		return sym + "****"
	}
	neg := amount.IsNegative()
	abs := amount.Abs()
	places := CurrencyDecimals(currency)
	fixed := abs.StringFixed(places)
	parts := strings.SplitN(fixed, ".", 2)
	intPart := addThousandsCommas(parts[0])
	var formatted string
	if len(parts) == 2 {
		formatted = intPart + "." + parts[1]
	} else {
		formatted = intPart
	}
	if neg {
		return "-" + sym + formatted
	}
	return sym + formatted
}

// FormatSignedMoney adds an explicit + sign for positive deltas.
func FormatSignedMoney(amount decimal.Decimal, currency string, privacy bool) string {
	if privacy {
		sym := CurrencySymbol(currency)
		if amount.IsNegative() {
			return "-" + sym + "****"
		}
		if amount.IsPositive() {
			return "+" + sym + "****"
		}
		return sym + "****"
	}
	base := FormatMoney(amount, currency, false)
	if amount.IsPositive() {
		return "+" + base
	}
	return base
}

// FormatCompactMoney formats axis/sidebar labels concisely (e.g., $142.8k, $1.25M).
func FormatCompactMoney(amount decimal.Decimal, currency string, privacy bool) string {
	sym := CurrencySymbol(currency)
	if privacy {
		return sym + "****"
	}
	neg := amount.IsNegative()
	abs := amount.Abs()
	val, _ := abs.Float64()

	var body string
	switch {
	case val >= 1_000_000_000:
		body = fmt.Sprintf("%.2fB", val/1_000_000_000)
	case val >= 1_000_000:
		body = fmt.Sprintf("%.2fM", val/1_000_000)
	case val >= 10_000:
		body = fmt.Sprintf("%.1fk", val/1_000)
	default:
		return FormatMoney(amount, currency, false)
	}
	if neg {
		return "-" + sym + body
	}
	return sym + body
}

// FormatShares formats fractional share counts cleanly without trailing decimal zeroes (up to 6 decimal places).
func FormatShares(shares decimal.Decimal, privacy bool) string {
	if privacy {
		return "***"
	}
	rounded := shares.Round(6)
	s := rounded.String()
	return s
}

func FormatPct(pct decimal.Decimal, signed bool) string {
	s := pct.StringFixed(2) + "%"
	if signed && pct.IsPositive() {
		return "+" + s
	}
	return s
}

func addThousandsCommas(digits string) string {
	n := len(digits)
	if n <= 3 {
		return digits
	}
	var b strings.Builder
	rem := n % 3
	if rem > 0 {
		b.WriteString(digits[:rem])
		if n > rem {
			b.WriteByte(',')
		}
	}
	for i := rem; i < n; i += 3 {
		b.WriteString(digits[i : i+3])
		if i+3 < n {
			b.WriteByte(',')
		}
	}
	return b.String()
}
