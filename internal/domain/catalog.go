package domain

import (
	"sort"
	"strings"
)

const (
	CatAll           = "All"
	CatWatchlist     = "Watchlist ★"
	CatCoreETFs      = "Core ETFs"
	CatAISemis       = "AI & Semis"
	CatMegaCap       = "Mega Cap"
	CatMacro         = "Macro & Rates"
	CatFinanceHealth = "Finance & Health"
)

var UniverseCategories = []string{
	CatAll,
	CatWatchlist,
	CatCoreETFs,
	CatAISemis,
	CatMegaCap,
	CatMacro,
	CatFinanceHealth,
}

type AccountPreset struct {
	Name     string
	Type     AccountType
	Currency string
}

var PopularAccountPresets = []AccountPreset{
	{Name: "IBKR", Type: AccountBroker, Currency: "USD"},
	{Name: "Fidelity", Type: AccountBroker, Currency: "USD"},
	{Name: "Schwab", Type: AccountBroker, Currency: "USD"},
	{Name: "Robinhood", Type: AccountBroker, Currency: "USD"},
	{Name: "Chase", Type: AccountBank, Currency: "USD"},
	{Name: "HSBC", Type: AccountBank, Currency: "HKD"},
	{Name: "Wise", Type: AccountBank, Currency: "USD"},
	{Name: "Citi", Type: AccountBank, Currency: "USD"},
}

// CuratedUniverse powers the Discover / Quant Signal Screener and instant offline autocomplete.
var CuratedUniverse = []TickerMatch{
	// Core ETFs
	{Symbol: "SPY", Name: "SPDR S&P 500 ETF Trust", Exchange: "NYSE", Type: "ETF", Category: CatCoreETFs},
	{Symbol: "VOO", Name: "Vanguard S&P 500 ETF", Exchange: "NYSE", Type: "ETF", Category: CatCoreETFs},
	{Symbol: "QQQ", Name: "Invesco QQQ Nasdaq-100 ETF", Exchange: "NASDAQ", Type: "ETF", Category: CatCoreETFs},
	{Symbol: "IWM", Name: "iShares Russell 2000 Small-Cap ETF", Exchange: "NYSE", Type: "ETF", Category: CatCoreETFs},
	{Symbol: "SCHD", Name: "Schwab US Dividend Equity ETF", Exchange: "NYSE", Type: "ETF", Category: CatCoreETFs},
	{Symbol: "VTI", Name: "Vanguard Total Stock Market ETF", Exchange: "NYSE", Type: "ETF", Category: CatCoreETFs},

	// AI & Semiconductors
	{Symbol: "NVDA", Name: "NVIDIA Corporation", Exchange: "NASDAQ", Type: "EQUITY", Category: CatAISemis},
	{Symbol: "AVGO", Name: "Broadcom Inc.", Exchange: "NASDAQ", Type: "EQUITY", Category: CatAISemis},
	{Symbol: "AMD", Name: "Advanced Micro Devices", Exchange: "NASDAQ", Type: "EQUITY", Category: CatAISemis},
	{Symbol: "TSM", Name: "Taiwan Semiconductor Mfg", Exchange: "NYSE", Type: "EQUITY", Category: CatAISemis},
	{Symbol: "ASML", Name: "ASML Holding N.V.", Exchange: "NASDAQ", Type: "EQUITY", Category: CatAISemis},
	{Symbol: "PLTR", Name: "Palantir Technologies", Exchange: "NASDAQ", Type: "EQUITY", Category: CatAISemis},
	{Symbol: "SMH", Name: "VanEck Semiconductor ETF", Exchange: "NASDAQ", Type: "ETF", Category: CatAISemis},
	{Symbol: "ARM", Name: "Arm Holdings plc", Exchange: "NASDAQ", Type: "EQUITY", Category: CatAISemis},

	// Mega Cap Tech & Consumer
	{Symbol: "AAPL", Name: "Apple Inc.", Exchange: "NASDAQ", Type: "EQUITY", Category: CatMegaCap},
	{Symbol: "MSFT", Name: "Microsoft Corporation", Exchange: "NASDAQ", Type: "EQUITY", Category: CatMegaCap},
	{Symbol: "AMZN", Name: "Amazon.com Inc.", Exchange: "NASDAQ", Type: "EQUITY", Category: CatMegaCap},
	{Symbol: "GOOGL", Name: "Alphabet Inc.", Exchange: "NASDAQ", Type: "EQUITY", Category: CatMegaCap},
	{Symbol: "META", Name: "Meta Platforms Inc.", Exchange: "NASDAQ", Type: "EQUITY", Category: CatMegaCap},
	{Symbol: "TSLA", Name: "Tesla Inc.", Exchange: "NASDAQ", Type: "EQUITY", Category: CatMegaCap},
	{Symbol: "NFLX", Name: "Netflix Inc.", Exchange: "NASDAQ", Type: "EQUITY", Category: CatMegaCap},
	{Symbol: "COST", Name: "Costco Wholesale Corp", Exchange: "NASDAQ", Type: "EQUITY", Category: CatMegaCap},

	// Macro, Commodities & Rates
	{Symbol: "GLD", Name: "SPDR Gold Shares ETF", Exchange: "NYSE", Type: "ETF", Category: CatMacro},
	{Symbol: "TLT", Name: "iShares 20+ Year Treasury Bond ETF", Exchange: "NASDAQ", Type: "ETF", Category: CatMacro},
	{Symbol: "IBIT", Name: "iShares Bitcoin Trust ETF", Exchange: "NASDAQ", Type: "ETF", Category: CatMacro},
	{Symbol: "XLE", Name: "Energy Select Sector SPDR ETF", Exchange: "NYSE", Type: "ETF", Category: CatMacro},
	{Symbol: "SLV", Name: "iShares Silver Trust ETF", Exchange: "NYSE", Type: "ETF", Category: CatMacro},

	// Finance, Healthcare & Industrials
	{Symbol: "BRK-B", Name: "Berkshire Hathaway Class B", Exchange: "NYSE", Type: "EQUITY", Category: CatFinanceHealth},
	{Symbol: "JPM", Name: "JPMorgan Chase & Co.", Exchange: "NYSE", Type: "EQUITY", Category: CatFinanceHealth},
	{Symbol: "V", Name: "Visa Inc.", Exchange: "NYSE", Type: "EQUITY", Category: CatFinanceHealth},
	{Symbol: "GS", Name: "Goldman Sachs Group", Exchange: "NYSE", Type: "EQUITY", Category: CatFinanceHealth},
	{Symbol: "LLY", Name: "Eli Lilly and Company", Exchange: "NYSE", Type: "EQUITY", Category: CatFinanceHealth},
	{Symbol: "UNH", Name: "UnitedHealth Group", Exchange: "NYSE", Type: "EQUITY", Category: CatFinanceHealth},
	{Symbol: "COIN", Name: "Coinbase Global Inc.", Exchange: "NASDAQ", Type: "EQUITY", Category: CatFinanceHealth},
}

// DefaultScreeningSymbols returns a balanced default batch of tickers scanned on Discover launch.
var DefaultScreeningSymbols = []string{
	"SPY", "QQQ", "VOO", "SMH", "GLD", "TLT", "IBIT",
	"NVDA", "AAPL", "MSFT", "AMZN", "GOOGL", "META", "TSLA",
	"AVGO", "AMD", "TSM", "PLTR", "NFLX", "COST", "BRK-B", "JPM", "LLY", "COIN",
}

func SearchLocalCatalog(query string, limit int) []TickerMatch {
	q := strings.ToUpper(strings.TrimSpace(query))
	if limit <= 0 {
		limit = 8
	}
	if q == "" {
		if len(CuratedUniverse) <= limit {
			return CuratedUniverse
		}
		return CuratedUniverse[:limit]
	}

	type scored struct {
		item  TickerMatch
		score int
	}
	var matches []scored
	for _, item := range CuratedUniverse {
		sym := strings.ToUpper(item.Symbol)
		name := strings.ToUpper(item.Name)
		cat := strings.ToUpper(item.Category)
		score := 0
		switch {
		case sym == q:
			score = 100
		case strings.HasPrefix(sym, q):
			score = 85
		case strings.Contains(sym, q):
			score = 70
		case strings.Contains(name, q):
			score = 55
		case strings.Contains(cat, q):
			score = 35
		}
		if score > 0 {
			matches = append(matches, scored{item: item, score: score})
		}
	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		return matches[i].item.Symbol < matches[j].item.Symbol
	})
	if len(matches) > limit {
		matches = matches[:limit]
	}
	out := make([]TickerMatch, len(matches))
	for i, m := range matches {
		out[i] = m.item
	}
	return out
}

func DefaultQuantStrategies() []QuantStrategy {
	return []QuantStrategy{
		{
			Name:           "EMA Trend + RSI Filter",
			Description:    "Momentum crossover entering on fast/slow EMA bull cross with non-overbought RSI",
			EntryRule:      "cross_up(ema(12), ema(26)) and rsi(14) < 72",
			ExitRule:       "cross_down(ema(12), ema(26)) or rsi(14) > 84",
			StopLossPct:    7.0,
			TakeProfitPct:  0,
			FeeBps:         5,
			InitialCapital: 10000,
			IsBuiltin:      true,
		},
		{
			Name:           "RSI(14) Mean Reversion",
			Description:    "Buys oversold pullbacks inside a primary 200-day uptrend; exits on mean recovery",
			EntryRule:      "rsi(14) < 34 and close > sma(150)",
			ExitRule:       "rsi(14) > 66 or close < sma(200)",
			StopLossPct:    6.0,
			TakeProfitPct:  16.0,
			FeeBps:         5,
			InitialCapital: 10000,
			IsBuiltin:      true,
		},
		{
			Name:           "Bollinger 2σ Rebound",
			Description:    "Statistical lower-band pierce reversion back above the 20-day moving average",
			EntryRule:      "close < bb_lower(20, 2.0) and rsi(14) < 38",
			ExitRule:       "close > bb_upper(20, 1.8) or rsi(14) > 70",
			StopLossPct:    6.5,
			TakeProfitPct:  0,
			FeeBps:         5,
			InitialCapital: 10000,
			IsBuiltin:      true,
		},
		{
			Name:           "Donchian 20D Breakout",
			Description:    "Turtle-style 20-day channel high breakout with 10-day trailing channel exit",
			EntryRule:      "close > prev_highest(20) and volume > 0.9 * vol_sma(20)",
			ExitRule:       "close < prev_lowest(10)",
			StopLossPct:    8.0,
			TakeProfitPct:  0,
			FeeBps:         5,
			InitialCapital: 10000,
			IsBuiltin:      true,
		},
		{
			Name:           "MACD Momentum Ignition",
			Description:    "MACD histogram turn positive while price holds above 50-day SMA trend",
			EntryRule:      "cross_up(macd(), macd_signal()) and close > sma(50)",
			ExitRule:       "cross_down(macd(), macd_signal()) and rsi(14) < 52",
			StopLossPct:    7.0,
			TakeProfitPct:  25.0,
			FeeBps:         5,
			InitialCapital: 10000,
			IsBuiltin:      true,
		},
		{
			Name:           "Golden Cross (SMA 20/50)",
			Description:    "Classic medium-term institutional trend follower with low turnover",
			EntryRule:      "sma(20) > sma(50) and roc(20) > 2.0",
			ExitRule:       "cross_down(sma(20), sma(50))",
			StopLossPct:    9.0,
			TakeProfitPct:  0,
			FeeBps:         5,
			InitialCapital: 10000,
			IsBuiltin:      true,
		},
	}
}
