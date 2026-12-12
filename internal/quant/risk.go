package quant

import (
	"math"
	"sort"

	"github.com/JasonHonKL/Myrida/internal/domain"
)

type PortfolioRiskMetrics struct {
	HasData              bool    `json:"has_data"`
	SampleDays           int     `json:"sample_days"`
	BetaSPY              float64 `json:"beta_spy"`
	CorrSPY              float64 `json:"corr_spy"`
	HasBenchmark         bool    `json:"has_benchmark"`
	AnnualVolPct         float64 `json:"annual_vol_pct"`
	SharpeRatio          float64 `json:"sharpe_ratio"`
	SortinoRatio         float64 `json:"sortino_ratio"`
	MaxDrawdown1YPct     float64 `json:"max_drawdown_1y_pct"`
	VaR95DailyPct        float64 `json:"var_95_daily_pct"`  // positive magnitude %, e.g. 1.85 means 95% 1D VaR is -1.85%
	VaR95DailyBase       float64 `json:"var_95_daily_base"` // in base currency
	CVaR95DailyPct       float64 `json:"cvar_95_daily_pct"` // Expected shortfall %
	CVaR95DailyBase      float64 `json:"cvar_95_daily_base"`
	TopHoldingSymbol     string  `json:"top_holding_symbol"`
	TopHoldingPct        float64 `json:"top_holding_pct"`
	Top3ConcentrationPct float64 `json:"top3_concentration_pct"`
	EffectivePositions   float64 `json:"effective_positions"` // 1 / Herfindahl-Hirschman Index across risky assets
	AvgPairwiseCorr      float64 `json:"avg_pairwise_corr"`
	RiskRegime           string  `json:"risk_regime"`
}

// ComputePortfolioRisk calculates institutional portfolio risk metrics (Beta vs SPY, Annualized Volatility,
// Sharpe/Sortino, Historical 95% Daily VaR & Expected Shortfall CVaR, HHI Effective N, and Average Pairwise Correlation).
func ComputePortfolioRisk(
	summary domain.PortfolioSummary,
	ohlcvMap map[string][]domain.OHLCVBar,
) PortfolioRiskMetrics {
	totalNW, _ := summary.TotalNetWorth.Float64()
	if totalNW <= 0 || len(summary.Holdings) == 0 {
		return PortfolioRiskMetrics{
			RiskRegime: "ALL CASH / NO EQUITY RISK",
		}
	}

	// Concentration metrics from current weights (% of Total Net Worth).
	topSym := summary.Holdings[0].Symbol
	topPct, _ := summary.Holdings[0].WeightNetWorth.Float64()
	top3 := 0.0
	hhiInvested := 0.0
	for i, h := range summary.Holdings {
		wNW, _ := h.WeightNetWorth.Float64()
		wInv, _ := h.WeightInvested.Float64()
		if i < 3 {
			top3 += wNW
		}
		fracInv := wInv / 100.0
		hhiInvested += fracInv * fracInv
	}
	effN := 0.0
	if hhiInvested > 1e-9 {
		effN = 1.0 / hhiInvested
	}

	// Build date -> daily return map for each holding + SPY benchmark.
	type assetRet struct {
		symbol string
		weight float64 // fraction of Total Net Worth (cash carries 0 daily return variance)
		retMap map[string]float64
	}

	var assets []assetRet
	dateCounts := make(map[string]int)

	for _, h := range summary.Holdings {
		bars := ohlcvMap[h.Symbol]
		if len(bars) < 15 {
			continue
		}
		rm := make(map[string]float64, len(bars)-1)
		for i := 1; i < len(bars); i++ {
			if bars[i-1].Close > 0 && bars[i].Close > 0 {
				r := (bars[i].Close / bars[i-1].Close) - 1.0
				rm[bars[i].Date] = r
				dateCounts[bars[i].Date]++
			}
		}
		w, _ := h.WeightNetWorth.Float64()
		assets = append(assets, assetRet{
			symbol: h.Symbol,
			weight: w / 100.0,
			retMap: rm,
		})
	}

	if len(assets) == 0 {
		return PortfolioRiskMetrics{
			TopHoldingSymbol:     topSym,
			TopHoldingPct:        topPct,
			Top3ConcentrationPct: top3,
			EffectivePositions:   effN,
			RiskRegime:           classifyRiskRegime(0, topPct, summary.CashPct.InexactFloat64()),
		}
	}

	// Collect sorted trading dates where at least one held asset traded.
	var dates []string
	for d := range dateCounts {
		dates = append(dates, d)
	}
	sort.Strings(dates)
	if len(dates) > 252 {
		dates = dates[len(dates)-252:]
	}

	if len(dates) < 10 {
		return PortfolioRiskMetrics{
			TopHoldingSymbol:     topSym,
			TopHoldingPct:        topPct,
			Top3ConcentrationPct: top3,
			EffectivePositions:   effN,
			RiskRegime:           classifyRiskRegime(0, topPct, summary.CashPct.InexactFloat64()),
		}
	}

	// Compute daily portfolio returns (cash portion earns daily risk-free accrual ~0% vol).
	portRets := make([]float64, len(dates))
	simEq := 1.0
	peakEq := 1.0
	maxDD := 0.0

	for t, d := range dates {
		rPort := 0.0
		for _, a := range assets {
			if r, ok := a.retMap[d]; ok {
				rPort += a.weight * r
			}
		}
		portRets[t] = rPort
		simEq *= (1.0 + rPort)
		if simEq > peakEq {
			peakEq = simEq
		}
		dd := ((simEq - peakEq) / peakEq) * 100.0
		if dd < maxDD {
			maxDD = dd
		}
	}

	sharpe, sortino, annVol := computeReturnRatios(portRets)

	// Historical 95% Daily VaR & CVaR (Expected Shortfall).
	sortedRets := make([]float64, len(portRets))
	copy(sortedRets, portRets)
	sort.Float64s(sortedRets)

	cutoffIdx := int(math.Floor(0.05 * float64(len(sortedRets))))
	if cutoffIdx < 0 {
		cutoffIdx = 0
	}
	if cutoffIdx >= len(sortedRets) {
		cutoffIdx = len(sortedRets) - 1
	}
	var95Pct := math.Max(0, -sortedRets[cutoffIdx]*100.0)
	tailSum := 0.0
	tailCount := cutoffIdx + 1
	for i := 0; i <= cutoffIdx; i++ {
		tailSum += sortedRets[i]
	}
	cvar95Pct := math.Max(0, -(tailSum/float64(tailCount))*100.0)

	// Beta & correlation against SPY (or VOO fallback if SPY isn't cached yet).
	spyBars := ohlcvMap["SPY"]
	if len(spyBars) < 15 {
		spyBars = ohlcvMap["VOO"]
	}
	betaSPY := 0.0
	corrSPY := 0.0
	hasBench := false
	if len(spyBars) >= 15 {
		spyMap := make(map[string]float64, len(spyBars))
		for i := 1; i < len(spyBars); i++ {
			if spyBars[i-1].Close > 0 {
				spyMap[spyBars[i].Date] = (spyBars[i].Close / spyBars[i-1].Close) - 1.0
			}
		}
		var xs, ys []float64
		for t, d := range dates {
			if sr, ok := spyMap[d]; ok {
				xs = append(xs, sr)
				ys = append(ys, portRets[t])
			}
		}
		if len(xs) >= 10 {
			betaSPY, corrSPY = computeBetaAndCorr(xs, ys)
			hasBench = true
		}
	}

	// Average pairwise correlation among held stocks.
	avgCorr := 0.0
	if len(assets) >= 2 {
		pairSum := 0.0
		pairCount := 0
		for i := 0; i < len(assets); i++ {
			for j := i + 1; j < len(assets); j++ {
				var xs, ys []float64
				for _, d := range dates {
					r1, ok1 := assets[i].retMap[d]
					r2, ok2 := assets[j].retMap[d]
					if ok1 && ok2 {
						xs = append(xs, r1)
						ys = append(ys, r2)
					}
				}
				if len(xs) >= 10 {
					_, c := computeBetaAndCorr(xs, ys)
					pairSum += c
					pairCount++
				}
			}
		}
		if pairCount > 0 {
			avgCorr = pairSum / float64(pairCount)
		}
	}

	return PortfolioRiskMetrics{
		HasData:              true,
		SampleDays:           len(dates),
		BetaSPY:              betaSPY,
		CorrSPY:              corrSPY,
		HasBenchmark:         hasBench,
		AnnualVolPct:         annVol,
		SharpeRatio:          sharpe,
		SortinoRatio:         sortino,
		MaxDrawdown1YPct:     maxDD,
		VaR95DailyPct:        var95Pct,
		VaR95DailyBase:       totalNW * (var95Pct / 100.0),
		CVaR95DailyPct:       cvar95Pct,
		CVaR95DailyBase:      totalNW * (cvar95Pct / 100.0),
		TopHoldingSymbol:     topSym,
		TopHoldingPct:        topPct,
		Top3ConcentrationPct: top3,
		EffectivePositions:   effN,
		AvgPairwiseCorr:      avgCorr,
		RiskRegime:           classifyRiskRegime(annVol, topPct, summary.CashPct.InexactFloat64()),
	}
}

func computeBetaAndCorr(bench, asset []float64) (beta, corr float64) {
	n := len(bench)
	if n < 2 || len(asset) != n {
		return 0, 0
	}
	mx, my := 0.0, 0.0
	for i := 0; i < n; i++ {
		mx += bench[i]
		my += asset[i]
	}
	mx /= float64(n)
	my /= float64(n)

	cov, vx, vy := 0.0, 0.0, 0.0
	for i := 0; i < n; i++ {
		dx := bench[i] - mx
		dy := asset[i] - my
		cov += dx * dy
		vx += dx * dx
		vy += dy * dy
	}
	if vx > 1e-12 {
		beta = cov / vx
	}
	if vx > 1e-12 && vy > 1e-12 {
		corr = cov / math.Sqrt(vx*vy)
	}
	return beta, corr
}

func classifyRiskRegime(annVol, topHoldingPct, cashPct float64) string {
	switch {
	case cashPct >= 65:
		return "DEFENSIVE / CASH-HEAVY"
	case topHoldingPct >= 45 || annVol >= 28:
		return "AGGRESSIVE / CONCENTRATED"
	case annVol >= 16 || topHoldingPct >= 25:
		return "GROWTH / MODERATE-HIGH"
	default:
		return "BALANCED / DIVERSIFIED"
	}
}
