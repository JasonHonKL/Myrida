package quant

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/shopspring/decimal"
)

func syntheticBars(n int) []domain.OHLCVBar {
	bars := make([]domain.OHLCVBar, n)
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	px := 100.0
	for i := 0; i < n; i++ {
		// Create realistic cyclical uptrend waves so crossovers, RSI swings, and breakouts fire.
		wave := math.Sin(float64(i)/9.0) * 6.5
		trend := float64(i) * 0.25
		cls := math.Max(15.0, px+trend+wave)
		op := cls - 0.6*math.Cos(float64(i)/5.0)
		hi := math.Max(op, cls) + 1.8
		lo := math.Min(op, cls) - 1.8
		d := start.AddDate(0, 0, i)
		bars[i] = domain.OHLCVBar{
			Date:   d.Format("2006-01-02"),
			Time:   d,
			Open:   op,
			High:   hi,
			Low:    lo,
			Close:  cls,
			Volume: 1_000_000 + float64((i%11)*120_000),
		}
	}
	return bars
}

func TestDSLValidationAndBuiltinStrategies(t *testing.T) {
	bars := syntheticBars(260)

	// Every built-in strategy must validate and backtest cleanly.
	for _, st := range domain.DefaultQuantStrategies() {
		if err := ValidateRule(st.EntryRule); err != nil {
			t.Fatalf("builtin strategy %q invalid entry rule %q: %v", st.Name, st.EntryRule, err)
		}
		if err := ValidateRule(st.ExitRule); err != nil {
			t.Fatalf("builtin strategy %q invalid exit rule %q: %v", st.Name, st.ExitRule, err)
		}
		res, err := RunBacktest("NVDA", domain.Range1Y, st, bars)
		if err != nil {
			t.Fatalf("RunBacktest(%s) failed: %v", st.Name, err)
		}
		if len(res.Curve) != len(bars) || res.FinalEquity <= 0 || res.BenchmarkFinal <= 0 {
			t.Fatalf("unexpected backtest output for %s: final=%.2f bench=%.2f", st.Name, res.FinalEquity, res.BenchmarkFinal)
		}
	}

	// Custom user-authored quant expression with compound operators.
	custom := domain.QuantStrategy{
		Name:           "Custom Quant Alpha",
		EntryRule:      "(rsi(14) < 48 and close > sma(30)) or cross_up(ema(10), ema(25))",
		ExitRule:       "rsi(14) > 74 or cross_down(ema(10), ema(25))",
		StopLossPct:    5.0,
		TakeProfitPct:  18.0,
		FeeBps:         5.0,
		InitialCapital: 25000,
	}
	res, err := RunBacktest("NVDA", domain.Range1Y, custom, bars)
	if err != nil {
		t.Fatalf("custom backtest failed: %v", err)
	}
	if res.TotalTrades == 0 {
		t.Fatalf("expected trades to trigger on cyclical wave series")
	}

	// Invalid expressions must return descriptive errors.
	if err := ValidateRule("sma(20) + 5"); err == nil {
		t.Fatalf("expected non-boolean rule to fail validation")
	}
	if err := ValidateRule("unknown_func(14) < 30"); err == nil {
		t.Fatalf("expected unknown function to fail validation")
	}
}

func TestScreenerScoringAndRanking(t *testing.T) {
	barsUp := syntheticBars(120)
	items := []domain.TickerMatch{
		{Symbol: "NVDA", Name: "NVIDIA Corp", Category: domain.CatAISemis},
		{Symbol: "VOO", Name: "Vanguard S&P 500", Category: domain.CatCoreETFs},
	}
	quotes := map[string]domain.Quote{
		"NVDA": {Symbol: "NVDA", Price: decimal.NewFromFloat(barsUp[len(barsUp)-1].Close), PrevClose: decimal.NewFromFloat(barsUp[len(barsUp)-2].Close)},
	}
	ohlcv := map[string][]domain.OHLCVBar{
		"NVDA": barsUp,
	}
	strat := domain.DefaultQuantStrategies()[0]
	rows := ScreenUniverse(items, nil, quotes, ohlcv, strat, SortByScore)
	if len(rows) != 2 || rows[0].Symbol != "NVDA" || !rows[0].HasData || rows[0].QuantScore <= 0 || rows[0].Sparkline == "" {
		t.Fatalf("unexpected screener rows: %+v", rows)
	}
}


func TestPortfolioRiskSecurityDeepDiveAndJSONSafety(t *testing.T) {
	barsNVDA := syntheticBars(260)
	barsSPY := syntheticBars(260)

	sum := domain.PortfolioSummary{
		BaseCurrency:  "USD",
		TotalNetWorth: decimal.NewFromInt(100000),
		TotalCash:     decimal.NewFromInt(20000),
		TotalInvested: decimal.NewFromInt(80000),
		CashPct:       decimal.NewFromInt(20),
		InvestedPct:   decimal.NewFromInt(80),
		Holdings: []domain.HoldingRow{
			{
				Symbol:         "NVDA",
				ValueBase:      decimal.NewFromInt(50000),
				WeightNetWorth: decimal.NewFromInt(50),
				WeightInvested: decimal.RequireFromString("62.5"),
			},
			{
				Symbol:         "SPY",
				ValueBase:      decimal.NewFromInt(30000),
				WeightNetWorth: decimal.NewFromInt(30),
				WeightInvested: decimal.RequireFromString("37.5"),
			},
		},
	}

	ohlcv := map[string][]domain.OHLCVBar{
		"NVDA": barsNVDA,
		"SPY":  barsSPY,
	}

	rk := ComputePortfolioRisk(sum, ohlcv)
	if !rk.HasData || !rk.HasBenchmark || rk.EffectivePositions <= 1.0 {
		t.Fatalf("unexpected portfolio risk output: %+v", rk)
	}
	if _, err := json.Marshal(rk); err != nil {
		t.Fatalf("PortfolioRiskMetrics failed JSON marshal: %v", err)
	}

	dd := BuildSecurityDeepDive("NVDA", domain.Range1Y, nil, barsNVDA, domain.DefaultQuantStrategies(), true)
	if !dd.HasData || !dd.HasSMA200 || dd.TotalStrategies == 0 || len(dd.ChartBars) == 0 {
		t.Fatalf("unexpected SecurityDeepDive output: hasData=%v sma200=%v strats=%d", dd.HasData, dd.HasSMA200, dd.TotalStrategies)
	}
	if _, err := json.Marshal(dd); err != nil {
		t.Fatalf("SecurityDeepDive failed JSON marshal: %v", err)
	}
}
