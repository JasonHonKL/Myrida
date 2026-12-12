package quant

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/JasonHonKL/Myrida/internal/domain"
)

type SortField string

const (
	SortByScore    SortField = "Quant Score"
	SortBySignal   SortField = "Strategy Signal"
	SortByMom1M    SortField = "1M Momentum"
	SortBySharpe   SortField = "1Y Sharpe"
	SortByRSILow   SortField = "RSI (Low→High)"
	SortByDayChg   SortField = "1D Change"
)

var AllSortFields = []SortField{
	SortByScore,
	SortBySignal,
	SortByMom1M,
	SortBySharpe,
	SortByRSILow,
	SortByDayChg,
}

type ScreenerRow struct {
	Symbol         string
	Name           string
	Category       string
	Watchlisted    bool
	HasData        bool
	HasRSI         bool
	HasSMA20       bool
	HasSMA50       bool
	Price          float64
	DayChangePct   float64
	Return1MPct    float64
	Return3MPct    float64
	RSI14          float64
	SMA20          float64
	SMA50          float64
	TrendLabel     string  // "BULL ↑", "RECOVER ↗", "PULLBACK ↘", "BEAR ↓"
	Sharpe1Y       float64
	AnnualVolPct   float64
	MaxDrawdownPct float64
	StratRetPct    float64 // Strategy backtest return over loaded window
	StratSharpe    float64
	SignalRank     int    // 3 = ENTRY TODAY, 2 = IN POSITION, 1 = NEUTRAL, 0 = EXIT
	StrategySignal string // "★ BUY ENTRY", "↗ IN POSITION", "· WAIT", "↘ EXIT"
	QuantScore     int    // 0..100 composite factor + strategy score
	Verdict        string // "STRONG BUY", "ACCUMULATE", "OVERSOLD BUY", "HOLD / WATCH", "CAUTIOUS"
	Sparkline      string
	Reasons        []string
}

var sparkBlocks = []rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

func BuildSparkline(values []float64, width int) string {
	if len(values) == 0 || width <= 0 {
		return ""
	}
	src := values
	if len(src) > width {
		src = src[len(src)-width:]
	}
	mn, mx := math.MaxFloat64, -math.MaxFloat64
	for _, v := range src {
		if math.IsNaN(v) {
			continue
		}
		if v < mn {
			mn = v
		}
		if v > mx {
			mx = v
		}
	}
	if mn == math.MaxFloat64 {
		return ""
	}
	span := mx - mn
	var b strings.Builder
	for _, v := range src {
		if math.IsNaN(v) {
			b.WriteRune(' ')
			continue
		}
		idx := 3
		if span > 1e-9 {
			norm := (v - mn) / span
			idx = int(math.Round(norm * float64(len(sparkBlocks)-1)))
			if idx < 0 {
				idx = 0
			}
			if idx >= len(sparkBlocks) {
				idx = len(sparkBlocks) - 1
			}
		}
		b.WriteRune(sparkBlocks[idx])
	}
	return b.String()
}

// ScreenUniverse scores and ranks the stock/ETF universe combining multi-factor technicals
// with the user's active QuantStrategy DSL signals.
func ScreenUniverse(
	items []domain.TickerMatch,
	watchlist map[string]domain.WatchlistItem,
	quotes map[string]domain.Quote,
	ohlcvMap map[string][]domain.OHLCVBar,
	strat domain.QuantStrategy,
	sortBy SortField,
) []ScreenerRow {
	rows := make([]ScreenerRow, 0, len(items))

	for _, item := range items {
		sym := strings.ToUpper(strings.TrimSpace(item.Symbol))
		_, isWatch := watchlist[sym]
		q, hasQ := quotes[sym]
		bars := ohlcvMap[sym]

		name := item.Name
		if name == "" && hasQ && q.Name != "" {
			name = q.Name
		}

		row := ScreenerRow{
			Symbol:         sym,
			Name:           name,
			Category:       item.Category,
			Watchlisted:    isWatch,
			TrendLabel:     "—",
			StrategySignal: "· LOADING",
			Verdict:        "PENDING DATA",
		}

		if hasQ && q.Price.IsPositive() {
			row.Price, _ = q.Price.Float64()
			prev, _ := q.PrevClose.Float64()
			if prev > 0 {
				row.DayChangePct = ((row.Price / prev) - 1.0) * 100.0
			}
			row.HasData = true
		}

		if len(bars) >= 5 {
			row.HasData = true
			closes := ExtractSeries(bars, "close")
			n := len(closes)
			lastClose := closes[n-1]
			if row.Price <= 0 {
				row.Price = lastClose
				if n >= 2 && closes[n-2] > 0 {
					row.DayChangePct = ((lastClose / closes[n-2]) - 1.0) * 100.0
				}
			}
			row.Sparkline = BuildSparkline(closes, 22)

			if n > 21 && closes[n-22] > 0 {
				row.Return1MPct = ((row.Price / closes[n-22]) - 1.0) * 100.0
			} else if closes[0] > 0 {
				row.Return1MPct = ((row.Price / closes[0]) - 1.0) * 100.0
			}
			if n > 63 && closes[n-64] > 0 {
				row.Return3MPct = ((row.Price / closes[n-64]) - 1.0) * 100.0
			}

			rsiArr := RSI(closes, 14)
			if !math.IsNaN(rsiArr[n-1]) {
				row.RSI14 = safeVal(rsiArr[n-1])
				row.HasRSI = true
			}

			sma20Arr := SMA(closes, 20)
			sma50Arr := SMA(closes, 50)
			if !math.IsNaN(sma20Arr[n-1]) {
				row.SMA20 = safeVal(sma20Arr[n-1])
				row.HasSMA20 = true
			}
			if !math.IsNaN(sma50Arr[n-1]) {
				row.SMA50 = safeVal(sma50Arr[n-1])
				row.HasSMA50 = true
			}

			// Daily returns & drawdown over loaded bars.
			dailyRets := make([]float64, 0, n-1)
			peak := closes[0]
			maxDD := 0.0
			for i := 1; i < n; i++ {
				if closes[i-1] > 0 {
					dailyRets = append(dailyRets, (closes[i]/closes[i-1])-1.0)
				}
				if closes[i] > peak {
					peak = closes[i]
				}
				if peak > 0 {
					dd := ((closes[i] - peak) / peak) * 100.0
					if dd < maxDD {
						maxDD = dd
					}
				}
			}
			row.Sharpe1Y, _, row.AnnualVolPct = computeReturnRatios(dailyRets)
			row.Sharpe1Y = safeVal(row.Sharpe1Y)
			row.AnnualVolPct = safeVal(row.AnnualVolPct)
			row.MaxDrawdownPct = safeVal(maxDD)

			// Trend classification
			switch {
			case row.HasSMA20 && row.HasSMA50:
				if row.Price > row.SMA20 && row.SMA20 > row.SMA50 {
					row.TrendLabel = "BULL ↑"
				} else if row.Price > row.SMA20 && row.SMA20 <= row.SMA50 {
					row.TrendLabel = "RECOVER ↗"
				} else if row.Price <= row.SMA20 && row.Price > row.SMA50 {
					row.TrendLabel = "PULLBACK ↘"
				} else {
					row.TrendLabel = "BEAR ↓"
				}
			case row.HasSMA20:
				if row.Price >= row.SMA20 {
					row.TrendLabel = "ABOVE 20D ↑"
				} else {
					row.TrendLabel = "BELOW 20D ↓"
				}
			}

			// Evaluate user's active Quant Strategy on this ticker!
			bt, err := RunBacktest(sym, domain.Range1Y, strat, bars)
			if err == nil {
				row.StratRetPct = bt.TotalReturnPct
				row.StratSharpe = bt.SharpeRatio
				switch bt.CurrentSignal {
				case "★ BUY SIGNAL TODAY":
					row.StrategySignal = "★ BUY ENTRY"
					row.SignalRank = 3
				case "↗ IN POSITION (HOLD)":
					row.StrategySignal = "↗ IN TREND"
					row.SignalRank = 2
				case "↘ EXIT SIGNAL TODAY":
					row.StrategySignal = "↘ EXIT RULE"
					row.SignalRank = 0
				default:
					row.StrategySignal = "· WAIT"
					row.SignalRank = 1
				}
			} else {
				row.StrategySignal = "· RULE ERR"
				row.SignalRank = 1
			}

			scoreStock(&row, strat.Name)
		}

		rows = append(rows, row)
	}

	sortScreenerRows(rows, sortBy)
	return rows
}

func scoreStock(r *ScreenerRow, stratName string) {
	score := 50.0
	var reasons []string

	// 1. Active Quant Strategy DSL alignment (+/- 22 pts)
	switch r.SignalRank {
	case 3:
		score += 22
		reasons = append(reasons, fmt.Sprintf("Fresh BUY trigger today on %q", stratName))
	case 2:
		score += 12
		reasons = append(reasons, fmt.Sprintf("Active long trend in %q (1Y strat: %+.1f%%)", stratName, r.StratRetPct))
	case 0:
		score -= 16
		reasons = append(reasons, fmt.Sprintf("Exit rule triggered on %q", stratName))
	}

	// 2. Trend regime (+/- 14 pts)
	switch r.TrendLabel {
	case "BULL ↑":
		score += 14
		reasons = append(reasons, "Price > SMA(20) > SMA(50) primary uptrend")
	case "RECOVER ↗":
		score += 7
		reasons = append(reasons, "Reclaiming 20-day moving average")
	case "PULLBACK ↘":
		score += 3
		reasons = append(reasons, "Pullback inside 50-day uptrend")
	case "BEAR ↓":
		score -= 12
		reasons = append(reasons, "Trading below both 20D & 50D moving averages")
	}

	// 3. Risk-adjusted Sharpe (+/- 12 pts)
	if r.Sharpe1Y >= 1.5 {
		score += 12
		reasons = append(reasons, fmt.Sprintf("Strong risk-adjusted Sharpe %.2f", r.Sharpe1Y))
	} else if r.Sharpe1Y >= 0.8 {
		score += 7
		reasons = append(reasons, fmt.Sprintf("Positive Sharpe %.2f (Vol %.0f%%)", r.Sharpe1Y, r.AnnualVolPct))
	} else if r.Sharpe1Y < 0 {
		score -= 9
	}

	// 4. RSI regime (+/- 8 pts)
	if r.HasRSI {
		switch {
		case r.RSI14 < 33:
			score += 8
			reasons = append(reasons, fmt.Sprintf("Oversold RSI(14) = %.1f (mean-reversion setup)", r.RSI14))
		case r.RSI14 >= 45 && r.RSI14 <= 68:
			score += 6
			reasons = append(reasons, fmt.Sprintf("Healthy momentum RSI(14) = %.1f", r.RSI14))
		case r.RSI14 > 78:
			score -= 8
			reasons = append(reasons, fmt.Sprintf("Overbought RSI(14) = %.1f (chase risk)", r.RSI14))
		}
	}

	// 5. 1-Month Momentum (+/- 6 pts)
	if r.Return1MPct >= 6 {
		score += 6
	} else if r.Return1MPct <= -10 {
		score -= 5
	}

	clamped := int(math.Round(math.Max(5, math.Min(99, score))))
	r.QuantScore = clamped

	switch {
	case clamped >= 80:
		r.Verdict = "STRONG BUY"
	case clamped >= 67:
		if r.HasRSI && r.RSI14 < 36 {
			r.Verdict = "OVERSOLD BUY"
		} else {
			r.Verdict = "ACCUMULATE"
		}
	case clamped >= 52:
		r.Verdict = "HOLD / WATCH"
	default:
		r.Verdict = "AVOID / WEAK"
	}

	if len(reasons) == 0 {
		reasons = append(reasons, fmt.Sprintf("1M return %+.1f%% • Sharpe %.2f", r.Return1MPct, r.Sharpe1Y))
	}
	r.Reasons = reasons
}

func sortScreenerRows(rows []ScreenerRow, sortBy SortField) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.HasData != b.HasData {
			return a.HasData
		}
		switch sortBy {
		case SortBySignal:
			if a.SignalRank != b.SignalRank {
				return a.SignalRank > b.SignalRank
			}
			return a.QuantScore > b.QuantScore
		case SortByMom1M:
			return a.Return1MPct > b.Return1MPct
		case SortBySharpe:
			return a.Sharpe1Y > b.Sharpe1Y
		case SortByRSILow:
			ra, rb := a.RSI14, b.RSI14
			if !a.HasRSI {
				ra = 999
			}
			if !b.HasRSI {
				rb = 999
			}
			return ra < rb
		case SortByDayChg:
			return a.DayChangePct > b.DayChangePct
		default: // SortByScore
			if a.QuantScore != b.QuantScore {
				return a.QuantScore > b.QuantScore
			}
			if a.SignalRank != b.SignalRank {
				return a.SignalRank > b.SignalRank
			}
			return a.Sharpe1Y > b.Sharpe1Y
		}
	})
}
