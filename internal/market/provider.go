package market

import (
	"context"
	"fmt"
	"strings"

	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/shopspring/decimal"
)

// Provider abstracts stock/ETF and FX market data so future API-key providers
// (Finnhub, TwelveData, Alpha Vantage, Polygon) can be plugged in alongside Yahoo Finance.
type Provider interface {
	Name() string
	FetchQuote(ctx context.Context, symbol string) (domain.Quote, error)
	FetchQuotes(ctx context.Context, symbols []string) ([]domain.Quote, error)
	FetchHistory(ctx context.Context, symbol string, tr domain.TimeRange) ([]domain.HistoricalPrice, *domain.Quote, error)
	SearchTickers(ctx context.Context, query string) ([]domain.TickerMatch, error)
}

// FXSymbol returns the canonical Yahoo-style FX pair ticker (e.g. "EURUSD=X").
func FXSymbol(fromCurrency, toCurrency string) string {
	from := strings.ToUpper(strings.TrimSpace(fromCurrency))
	to := strings.ToUpper(strings.TrimSpace(toCurrency))
	if from == "" || to == "" || from == to {
		return ""
	}
	return fmt.Sprintf("%s%s=X", from, to)
}

// ResolveFXRate looks up an FX conversion rate (1 unit of from -> X units of to)
// from a map of cached quotes, trying direct, inverse, and USD-cross pairs.
func ResolveFXRate(fromCurrency, toCurrency string, quotes map[string]domain.Quote) (decimal.Decimal, bool) {
	from := strings.ToUpper(strings.TrimSpace(fromCurrency))
	to := strings.ToUpper(strings.TrimSpace(toCurrency))
	if from == "" || to == "" || from == to {
		return decimal.NewFromInt(1), true
	}
	if direct, ok := quotes[FXSymbol(from, to)]; ok && direct.Price.IsPositive() {
		return direct.Price, true
	}
	if inv, ok := quotes[FXSymbol(to, from)]; ok && inv.Price.IsPositive() {
		return decimal.NewFromInt(1).Div(inv.Price), true
	}
	if from != "USD" && to != "USD" {
		fromUSD, ok1 := ResolveFXRate(from, "USD", quotes)
		usdTo, ok2 := ResolveFXRate("USD", to, quotes)
		if ok1 && ok2 {
			return fromUSD.Mul(usdTo), true
		}
	}
	return decimal.NewFromInt(1), false
}
