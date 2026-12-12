package quant

import (
	"math"
	"testing"
	"time"

	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/shopspring/decimal"
)

func analyticsBars(start time.Time, n int, base, drift, phase float64) []domain.OHLCVBar {
	bars := make([]domain.OHLCVBar, 0, n)
	price := base
	for i := 0; i < n; i++ {
		day := start.AddDate(0, 0, i)
		if i > 0 {
			ret := drift + 0.012*math.Sin(float64(i)*0.63+phase)
			price *= 1 + ret
		}
		bars = append(bars, domain.OHLCVBar{
			Date:   day.Format("2006-01-02"),
			Time:   day,
			Open:   price * 0.998,
			High:   price * 1.01,
			Low:    price * 0.99,
			Close:  price,
			Volume: 1_000_000 + float64(i)*10_000,
		})
	}
	return bars
}

func TestComputeRiskAnalytics(t *testing.T) {
	start := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	ohlcv := map[string][]domain.OHLCVBar{
		"SPY": analyticsBars(start, 90, 500, 0.0004, 0.2),
		"QQQ": analyticsBars(start, 90, 400, 0.0006, 0.6),
		"TLT": analyticsBars(start, 90, 90, -0.0002, 1.4),
		"GLD": analyticsBars(start, 90, 200, 0.0003, 2.0),
		"AAA": analyticsBars(start, 90, 100, 0.0010, 0.9),
		"BBB": analyticsBars(start, 90, 80, 0.0002, 2.6),
		"CCC": analyticsBars(start, 90, 60, -0.0004, 3.1),
	}
	weights := map[string]float64{"AAA": 30, "BBB": 25, "CCC": 15}
	summary := domain.PortfolioSummary{
		BaseCurrency:  "USD",
		TotalNetWorth: decimal.NewFromInt(100_000),
	}
	for symbol, weight := range weights {
		summary.Holdings = append(summary.Holdings, domain.HoldingRow{
			Symbol:         symbol,
			Name:           symbol + " Corp",
			WeightNetWorth: decimal.NewFromFloat(weight),
			ValueBase:      decimal.NewFromFloat(100_000 * weight / 100),
		})
	}

	analytics := ComputeRiskAnalytics(summary, ohlcv)
	if !analytics.HasData {
		t.Fatal("expected risk analytics data")
	}
	if analytics.SampleDays < 30 {
		t.Fatalf("sample days = %d, want >= 30", analytics.SampleDays)
	}
	if analytics.ExAnteVolPct <= 0 {
		t.Fatalf("ex-ante vol = %f, want > 0", analytics.ExAnteVolPct)
	}
	if len(analytics.Contributions) != 3 {
		t.Fatalf("contributions = %d, want 3", len(analytics.Contributions))
	}
	sum := 0.0
	for _, contribution := range analytics.Contributions {
		sum += contribution.RiskContributionPct
		if contribution.DaysToLiquidate <= 0 {
			t.Fatalf("%s has no liquidity estimate", contribution.Symbol)
		}
	}
	if math.Abs(sum-100) > 0.01 {
		t.Fatalf("risk contributions sum to %.4f, want 100", sum)
	}
	if len(analytics.CorrelationMatrix) < 2 {
		t.Fatal("expected correlation matrix")
	}
	for i, row := range analytics.CorrelationMatrix {
		if len(row) != len(analytics.CorrelationMatrix) {
			t.Fatalf("matrix row %d has length %d", i, len(row))
		}
		if math.Abs(row[i]-1) > 1e-9 {
			t.Fatalf("diagonal[%d] = %f, want 1", i, row[i])
		}
		for j, value := range row {
			if math.Abs(value-analytics.CorrelationMatrix[j][i]) > 1e-9 {
				t.Fatalf("matrix is not symmetric at %d,%d", i, j)
			}
		}
	}
	if len(analytics.Scenarios) == 0 {
		t.Fatal("expected stress scenarios")
	}
	if analytics.WorstDayPct >= 0 {
		t.Fatalf("worst day = %f, want negative", analytics.WorstDayPct)
	}
	if len(analytics.FactorBetas) == 0 {
		t.Fatal("expected factor betas")
	}
	pnl := ComputeFactorPnL(
		analytics,
		map[string]float64{"SPY": -1.2, "QQQ": 2.1, "TLT": 0.4, "GLD": 0.8, "IWM": -0.6},
		0.35,
		350,
		100_000,
	)
	if !pnl.HasData || len(pnl.Factors) == 0 {
		t.Fatal("expected factor P&L attribution")
	}
	if math.Abs(pnl.ExplainedPct+pnl.ResidualPct-pnl.TotalPnLPct) > 1e-9 {
		t.Fatalf("factor P&L does not reconcile: explained=%f residual=%f total=%f", pnl.ExplainedPct, pnl.ResidualPct, pnl.TotalPnLPct)
	}
	if math.Abs(pnl.TotalPnLPct-0.35) > 1e-9 {
		t.Fatalf("total P&L = %f, want 0.35", pnl.TotalPnLPct)
	}
}

func TestComputeRiskAnalyticsEmpty(t *testing.T) {
	analytics := ComputeRiskAnalytics(domain.PortfolioSummary{}, nil)
	if analytics.HasData {
		t.Fatal("empty portfolio should not have analytics")
	}
}
