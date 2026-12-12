package quant

import (
	"fmt"
	"math"
	"math/rand"
	"regexp"
	"sort"
	"strconv"

	"github.com/JasonHonKL/Myrida/internal/domain"
)

type SessionStats struct {
	Beta                 float64 `json:"beta"`
	JensenAlphaAnnPct    float64 `json:"jensen_alpha_ann_pct"`
	InformationRatio     float64 `json:"information_ratio"`
	TrackingErrorPct     float64 `json:"tracking_error_pct"`
	TStatSharpe          float64 `json:"t_stat_sharpe"`
	ProbabilisticSharpe  float64 `json:"probabilistic_sharpe"` // Bailey & Lopez de Prado PSR(0) in % (0..100)
	Skewness             float64 `json:"skewness"`
	ExcessKurtosis       float64 `json:"excess_kurtosis"`
	TailRatio            float64 `json:"tail_ratio"` // |P95| / |P05|
	VaR95DailyPct        float64 `json:"var_95_daily_pct"`
	CVaR95DailyPct       float64 `json:"cvar_95_daily_pct"`
	Lag1Autocorr         float64 `json:"lag1_autocorr"`
	SignalIC5D           float64 `json:"signal_ic_5d"`
	SignalIC20D          float64 `json:"signal_ic_20d"`
	AnnualTurnoverX      float64 `json:"annual_turnover_x"`
	BreakevenFeeBps      float64 `json:"breakeven_fee_bps"`
	PositiveDaysPct      float64 `json:"positive_days_pct"`
	QuantileP01          float64 `json:"quantile_p01"`
	QuantileP05          float64 `json:"quantile_p05"`
	QuantileP25          float64 `json:"quantile_p25"`
	QuantileP50          float64 `json:"quantile_p50"`
	QuantileP75          float64 `json:"quantile_p75"`
	QuantileP95          float64 `json:"quantile_p95"`
	QuantileP99          float64 `json:"quantile_p99"`
}

type MonthlyYearRow struct {
	Year      int        `json:"year"`
	Months    [12]float64 `json:"months"`
	HasMonth  [12]bool    `json:"has_month"`
	YTDPct    float64    `json:"ytd_pct"`
}

type MonteCarloSummary struct {
	Paths            int     `json:"paths"`
	HorizonDays      int     `json:"horizon_days"`
	P05ReturnPct     float64 `json:"p05_return_pct"`
	MedianReturnPct  float64 `json:"median_return_pct"`
	P95ReturnPct     float64 `json:"p95_return_pct"`
	MedianMaxDDPct   float64 `json:"median_max_dd_pct"`
	P95WorstDDPct    float64 `json:"p95_worst_dd_pct"`
	ProbLossPct      float64 `json:"prob_loss_pct"`
}

type ParamSweepGrid struct {
	Available        bool          `json:"available"`
	RowParamLabel    string        `json:"row_param_label"`
	ColParamLabel    string        `json:"col_param_label"`
	RowValues        [5]float64    `json:"row_values"`
	ColValues        [5]float64    `json:"col_values"`
	SharpeGrid       [5][5]float64 `json:"sharpe_grid"`
	OOSSharpeGrid    [5][5]float64 `json:"oos_sharpe_grid"`
	ReturnGrid       [5][5]float64 `json:"return_grid"`
	BaseRowIdx       int           `json:"base_row_idx"`
	BaseColIdx       int           `json:"base_col_idx"`
	BestRowIdx       int           `json:"best_row_idx"`
	BestColIdx       int           `json:"best_col_idx"`
	BestSharpe       float64       `json:"best_sharpe"`
	ProfitableCells  int           `json:"profitable_cells"`
	PositiveOOSCells int           `json:"positive_oos_cells"`
	PlateauScorePct  float64       `json:"plateau_score_pct"`
	OverfitVerdict   string        `json:"overfit_verdict"`
}

type CrossSectionAssetRow struct {
	Symbol        string  `json:"symbol"`
	ReturnPct     float64 `json:"return_pct"`
	BenchmarkPct  float64 `json:"benchmark_pct"`
	AlphaPct      float64 `json:"alpha_pct"`
	SharpeRatio   float64 `json:"sharpe_ratio"`
	OOSSharpe     float64 `json:"oos_sharpe"`
	MaxDDPct      float64 `json:"max_dd_pct"`
	WinRatePct    float64 `json:"win_rate_pct"`
	Trades        int     `json:"trades"`
	CurrentSignal string  `json:"current_signal"`
}

type CrossSectionReport struct {
	UniverseCount        int                    `json:"universe_count"`
	PositiveSharpeCount  int                    `json:"positive_sharpe_count"`
	BeatBenchmarkCount   int                    `json:"beat_benchmark_count"`
	HitRatePct           float64                `json:"hit_rate_pct"`
	EqualWeightReturnPct float64                `json:"equal_weight_return_pct"`
	EqualWeightSharpe    float64                `json:"equal_weight_sharpe"`
	EqualWeightSortino   float64                `json:"equal_weight_sortino"`
	EqualWeightMaxDDPct  float64                `json:"equal_weight_max_dd_pct"`
	EqualWeightAlphaPct  float64                `json:"equal_weight_alpha_pct"`
	MeanAssetSharpe      float64                `json:"mean_asset_sharpe"`
	MedianAssetAlphaPct  float64                `json:"median_asset_alpha_pct"`
	Assets               []CrossSectionAssetRow `json:"assets"`
}

type QuantSessionReport struct {
	Symbol       string             `json:"symbol"`
	Range        domain.TimeRange   `json:"range"`
	StrategyName string             `json:"strategy_name"`
	Stats        SessionStats       `json:"stats"`
	Monthly      []MonthlyYearRow   `json:"monthly"`
	MonteCarlo   MonteCarloSummary  `json:"monte_carlo"`
	Sweep        ParamSweepGrid     `json:"sweep"`
	CrossSection CrossSectionReport `json:"cross_section"`
}

// RunQuantSession builds an institutional research report: CAPM/IR decomposition, PSR(0) significance,
// higher moments, signal forward IC, monthly tearsheet matrix, stationary block-bootstrap Monte Carlo,
// 5x5 parameter plateau sweep, and cross-sectional multi-asset universe portfolio backtest.
func RunQuantSession(
	symbol string,
	tr domain.TimeRange,
	strat domain.QuantStrategy,
	bars []domain.OHLCVBar,
	bt *BacktestResult,
	universeOHLCV map[string][]domain.OHLCVBar,
) QuantSessionReport {
	rep := QuantSessionReport{
		Symbol:       symbol,
		Range:        tr,
		StrategyName: strat.Name,
	}

	if bt == nil && len(bars) >= 10 {
		if computed, err := RunBacktest(symbol, tr, strat, bars); err == nil {
			bt = &computed
		}
	}

	if bt != nil && len(bt.Curve) >= 10 {
		rep.Stats = computeSessionStats(bars, *bt)
		rep.Monthly = computeMonthlyMatrix(bt.Curve)
		rep.MonteCarlo = runBlockBootstrapMonteCarlo(bt.Curve, 240, 252)
	}
	if len(bars) >= 25 {
		rep.Sweep = runParameterSweep5x5(symbol, tr, strat, bars)
	}
	if len(universeOHLCV) > 0 {
		rep.CrossSection = runCrossSectionUniverse(tr, strat, universeOHLCV)
	}
	return rep
}

func computeSessionStats(bars []domain.OHLCVBar, bt BacktestResult) SessionStats {
	curve := bt.Curve
	n := len(curve)
	if n < 5 {
		return SessionStats{}
	}

	stratRets := make([]float64, 0, n-1)
	benchRets := make([]float64, 0, n-1)
	activeRets := make([]float64, 0, n-1)
	activeDaysRets := make([]float64, 0, n-1) // non-flat days when strategy had exposure

	posDays := 0
	investedDays := 0
	for i := 1; i < n; i++ {
		sr, br := 0.0, 0.0
		if curve[i-1].Equity > 0 {
			sr = (curve[i].Equity / curve[i-1].Equity) - 1.0
		}
		if curve[i-1].Benchmark > 0 {
			br = (curve[i].Benchmark / curve[i-1].Benchmark) - 1.0
		}
		stratRets = append(stratRets, sr)
		benchRets = append(benchRets, br)
		activeRets = append(activeRets, sr-br)
		if math.Abs(sr) > 1e-10 {
			investedDays++
			activeDaysRets = append(activeDaysRets, sr)
			if sr > 0 {
				posDays++
			}
		}
	}

	m := len(stratRets)
	if m < 4 {
		return SessionStats{}
	}

	// Beta & annualized Jensen's Alpha: E[R_s - rf] - Beta * E[R_b - rf]
	rfDaily := 0.035 / 252.0
	beta, _ := computeBetaAndCorr(benchRets, stratRets)
	meanS, stdS := meanAndStd(stratRets)
	meanB, _ := meanAndStd(benchRets)
	jensenDaily := (meanS - rfDaily) - beta*(meanB-rfDaily)
	jensenAnnPct := jensenDaily * 252.0 * 100.0

	// Tracking Error & Information Ratio
	meanAct, stdAct := meanAndStd(activeRets)
	teAnnPct := stdAct * math.Sqrt(252.0) * 100.0
	ir := 0.0
	if stdAct > 1e-12 {
		ir = (meanAct / stdAct) * math.Sqrt(252.0)
	}

	// Higher moments (Skewness & Excess Kurtosis)
	skew, exKurt := 0.0, 0.0
	if stdS > 1e-12 {
		m3, m4 := 0.0, 0.0
		for _, r := range stratRets {
			z := (r - meanS) / stdS
			z2 := z * z
			m3 += z2 * z
			m4 += z2 * z2
		}
		skew = m3 / float64(m)
		exKurt = (m4 / float64(m)) - 3.0
	}

	// Sharpe t-stat & Bailey-Lopez de Prado Probabilistic Sharpe Ratio PSR(0)
	years := float64(m) / 252.0
	tStat := bt.SharpeRatio * math.Sqrt(math.Max(0.1, years))
	srDaily := 0.0
	if stdS > 1e-12 {
		srDaily = (meanS - rfDaily) / stdS
	}
	psrDenomSq := 1.0 - skew*srDaily + ((exKurt+2.0)/4.0)*srDaily*srDaily
	if psrDenomSq < 0.05 {
		psrDenomSq = 0.05
	}
	psrZ := (srDaily * math.Sqrt(float64(m-1))) / math.Sqrt(psrDenomSq)
	psrPct := normalCDF(psrZ) * 100.0

	// Lag-1 autocorrelation of daily returns
	autocorr := 0.0
	if m >= 6 {
		_, ac := computeBetaAndCorr(stratRets[:m-1], stratRets[1:])
		autocorr = ac
	}

	// Quantiles, Tail Ratio, VaR95, CVaR95 (in % daily return)
	distSrc := stratRets
	if len(activeDaysRets) >= 10 {
		distSrc = activeDaysRets
	}
	sorted := make([]float64, len(stratRets))
	copy(sorted, stratRets)
	sort.Float64s(sorted)

	sortedDist := make([]float64, len(distSrc))
	copy(sortedDist, distSrc)
	sort.Float64s(sortedDist)

	qPct := func(arr []float64, p float64) float64 {
		if len(arr) == 0 {
			return 0
		}
		pos := p * float64(len(arr)-1)
		lo := int(math.Floor(pos))
		hi := int(math.Ceil(pos))
		if lo == hi || hi >= len(arr) {
			return arr[lo] * 100.0
		}
		w := pos - float64(lo)
		return (arr[lo]*(1.0-w) + arr[hi]*w) * 100.0
	}

	p05 := qPct(sortedDist, 0.05)
	p95 := qPct(sortedDist, 0.95)
	tailRatio := 0.0
	if math.Abs(p05) > 1e-6 {
		tailRatio = math.Abs(p95) / math.Abs(p05)
	}

	cut5 := int(math.Floor(0.05 * float64(len(sorted))))
	if cut5 < 0 {
		cut5 = 0
	}
	var95 := math.Max(0, -sorted[cut5]*100.0)
	tailSum := 0.0
	for i := 0; i <= cut5; i++ {
		tailSum += sorted[i]
	}
	cvar95 := math.Max(0, -(tailSum/float64(cut5+1))*100.0)

	// Turnover & Breakeven Execution Cost (bps per side)
	// Each closed round-trip trade has 2 sides; open trade has 1 side.
	sides := 0
	for _, trd := range bt.Trades {
		if trd.IsOpen {
			sides += 1
		} else {
			sides += 2
		}
	}
	annTurnover := 0.0
	if years > 0 {
		annTurnover = float64(sides) / years
	}
	// Gross return before current fee_bps: approx net total return + sides * fee_bps/100
	currentFeeCostPct := float64(sides) * (bt.Strategy.FeeBps / 100.0)
	grossRetPct := bt.TotalReturnPct + currentFeeCostPct
	breakevenBps := 0.0
	if sides > 0 && grossRetPct > 0 {
		breakevenBps = (grossRetPct / float64(sides)) * 100.0
	}

	// Signal Forward IC (5D and 20D): correlation between being invested/entry signal & forward asset returns
	ic5, ic20 := computeForwardSignalIC(bars, stratRets)

	posDaysPct := 0.0
	if investedDays > 0 {
		posDaysPct = (float64(posDays) / float64(investedDays)) * 100.0
	}

	return SessionStats{
		Beta:                safeVal(beta),
		JensenAlphaAnnPct:   safeVal(jensenAnnPct),
		InformationRatio:    safeVal(ir),
		TrackingErrorPct:    safeVal(teAnnPct),
		TStatSharpe:         safeVal(tStat),
		ProbabilisticSharpe: safeVal(psrPct),
		Skewness:            safeVal(skew),
		ExcessKurtosis:      safeVal(exKurt),
		TailRatio:           safeVal(tailRatio),
		VaR95DailyPct:       safeVal(var95),
		CVaR95DailyPct:      safeVal(cvar95),
		Lag1Autocorr:        safeVal(autocorr),
		SignalIC5D:          safeVal(ic5),
		SignalIC20D:         safeVal(ic20),
		AnnualTurnoverX:     safeVal(annTurnover),
		BreakevenFeeBps:     safeVal(breakevenBps),
		PositiveDaysPct:     safeVal(posDaysPct),
		QuantileP01:         safeVal(qPct(sortedDist, 0.01)),
		QuantileP05:         safeVal(p05),
		QuantileP25:         safeVal(qPct(sortedDist, 0.25)),
		QuantileP50:         safeVal(qPct(sortedDist, 0.50)),
		QuantileP75:         safeVal(qPct(sortedDist, 0.75)),
		QuantileP95:         safeVal(p95),
		QuantileP99:         safeVal(qPct(sortedDist, 0.99)),
	}
}

func computeForwardSignalIC(bars []domain.OHLCVBar, stratRets []float64) (ic5, ic20 float64) {
	n := len(bars)
	if n < 30 || len(stratRets) != n-1 {
		return 0, 0
	}
	// Daily exposure indicator: 1.0 when strategy took active risk on bar t+1, 0.0 when flat.
	sig := make([]float64, n-1)
	for i, r := range stratRets {
		if math.Abs(r) > 1e-10 {
			sig[i] = 1.0
		}
	}
	calcIC := func(horizon int) float64 {
		if n-1-horizon < 12 {
			return 0
		}
		var xs, ys []float64
		for i := 0; i < n-1-horizon; i++ {
			if bars[i].Close > 0 && bars[i+horizon].Close > 0 {
				fwd := (bars[i+horizon].Close / bars[i].Close) - 1.0
				xs = append(xs, sig[i])
				ys = append(ys, fwd)
			}
		}
		_, corr := computeBetaAndCorr(xs, ys)
		return safeVal(corr)
	}
	return calcIC(5), calcIC(20)
}

func computeMonthlyMatrix(curve []EquityPoint) []MonthlyYearRow {
	if len(curve) < 2 {
		return nil
	}
	type ymKey struct {
		year  int
		month int // 1..12
	}
	// Track start equity (from last bar of prior month, or first bar of first month) and end equity per (year, month).
	monthEndEq := make(map[ymKey]float64)
	var keys []ymKey
	seen := make(map[ymKey]bool)

	for _, pt := range curve {
		y := pt.Date.Year()
		m := int(pt.Date.Month())
		if y < 1990 {
			continue
		}
		k := ymKey{year: y, month: m}
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
		monthEndEq[k] = pt.Equity
	}
	if len(keys) == 0 {
		return nil
	}

	byYear := make(map[int]*MonthlyYearRow)
	var years []int
	prevEq := curve[0].Equity

	for _, k := range keys {
		endEq := monthEndEq[k]
		retPct := 0.0
		if prevEq > 0 {
			retPct = ((endEq / prevEq) - 1.0) * 100.0
		}
		prevEq = endEq

		row, ok := byYear[k.year]
		if !ok {
			row = &MonthlyYearRow{Year: k.year}
			byYear[k.year] = row
			years = append(years, k.year)
		}
		row.Months[k.month-1] = safeVal(retPct)
		row.HasMonth[k.month-1] = true
	}

	sort.Ints(years)
	out := make([]MonthlyYearRow, 0, len(years))
	for _, y := range years {
		r := byYear[y]
		comp := 1.0
		for m := 0; m < 12; m++ {
			if r.HasMonth[m] {
				comp *= (1.0 + r.Months[m]/100.0)
			}
		}
		r.YTDPct = safeVal((comp - 1.0) * 100.0)
		out = append(out, *r)
	}
	return out
}

func runBlockBootstrapMonteCarlo(curve []EquityPoint, paths, horizon int) MonteCarloSummary {
	n := len(curve)
	if n < 12 {
		return MonteCarloSummary{}
	}
	rets := make([]float64, 0, n-1)
	for i := 1; i < n; i++ {
		if curve[i-1].Equity > 0 {
			rets = append(rets, (curve[i].Equity/curve[i-1].Equity)-1.0)
		}
	}
	m := len(rets)
	if m < 10 {
		return MonteCarloSummary{}
	}

	rng := rand.New(rand.NewSource(42077)) // Deterministic seed for reproducible research tearsheets
	blockLen := 5
	endRets := make([]float64, paths)
	maxDDs := make([]float64, paths)
	losses := 0

	for p := 0; p < paths; p++ {
		eq := 1.0
		peak := 1.0
		worstDD := 0.0
		t := 0
		for t < horizon {
			start := rng.Intn(m)
			for b := 0; b < blockLen && t < horizon; b++ {
				r := rets[(start+b)%m]
				eq *= (1.0 + r)
				if eq > peak {
					peak = eq
				}
				dd := ((eq - peak) / peak) * 100.0
				if dd < worstDD {
					worstDD = dd
				}
				t++
			}
		}
		totRet := (eq - 1.0) * 100.0
		endRets[p] = totRet
		maxDDs[p] = worstDD
		if totRet < 0 {
			losses++
		}
	}

	sort.Float64s(endRets)
	sort.Float64s(maxDDs) // most negative at index 0

	idx05 := clampIdx(int(0.05*float64(paths)), paths)
	idx50 := clampIdx(paths/2, paths)
	idx95 := clampIdx(int(0.95*float64(paths)), paths)

	return MonteCarloSummary{
		Paths:           paths,
		HorizonDays:     horizon,
		P05ReturnPct:    safeVal(endRets[idx05]),
		MedianReturnPct: safeVal(endRets[idx50]),
		P95ReturnPct:    safeVal(endRets[idx95]),
		MedianMaxDDPct:  safeVal(maxDDs[idx50]),
		P95WorstDDPct:   safeVal(maxDDs[idx05]), // 5th percentile most negative drawdown
		ProbLossPct:     safeVal((float64(losses) / float64(paths)) * 100.0),
	}
}

var dslNumberSpanRE = regexp.MustCompile(`\d+(\.\d+)?`)

type paramTarget struct {
	inExit  bool
	start   int
	end     int
	baseVal float64
	isInt   bool
	label   string
}

func runParameterSweep5x5(symbol string, tr domain.TimeRange, strat domain.QuantStrategy, bars []domain.OHLCVBar) ParamSweepGrid {
	targets := discoverSweepTargets(strat)
	if len(targets) < 2 {
		return ParamSweepGrid{Available: false, OverfitVerdict: "INSUFFICIENT NUMERIC PARAMS"}
	}
	tRow := targets[0]
	tCol := targets[1]

	rowVals := buildParamGridValues(tRow.baseVal, tRow.isInt)
	colVals := buildParamGridValues(tCol.baseVal, tCol.isInt)

	grid := ParamSweepGrid{
		Available:     true,
		RowParamLabel: tRow.label,
		ColParamLabel: tCol.label,
		RowValues:     rowVals,
		ColValues:     colVals,
		BaseRowIdx:    2,
		BaseColIdx:    2,
		BestRowIdx:    2,
		BestColIdx:    2,
		BestSharpe:    -999,
	}

	profitable := 0
	posOOS := 0
	sharpePositive := 0

	for r := 0; r < 5; r++ {
		for c := 0; c < 5; c++ {
			cand := applyParamValues(strat, tRow, rowVals[r], tCol, colVals[c])
			bt, err := RunBacktest(symbol, tr, cand, bars)
			if err != nil {
				continue
			}
			grid.SharpeGrid[r][c] = safeVal(bt.SharpeRatio)
			grid.OOSSharpeGrid[r][c] = safeVal(bt.OutOfSampleSharpe)
			grid.ReturnGrid[r][c] = safeVal(bt.TotalReturnPct)

			if bt.TotalReturnPct > 0 {
				profitable++
			}
			if bt.SharpeRatio > 0 {
				sharpePositive++
			}
			if bt.OutOfSampleSharpe > 0 {
				posOOS++
			}
			if bt.SharpeRatio > grid.BestSharpe {
				grid.BestSharpe = safeVal(bt.SharpeRatio)
				grid.BestRowIdx = r
				grid.BestColIdx = c
			}
		}
	}

	grid.ProfitableCells = profitable
	grid.PositiveOOSCells = posOOS
	// Plateau Score blends % of grid with Sharpe > 0 (60%) + % with OOS Sharpe > 0 (40%).
	plateau := (0.60*float64(sharpePositive)/25.0 + 0.40*float64(posOOS)/25.0) * 100.0
	grid.PlateauScorePct = safeVal(plateau)

	switch {
	case plateau >= 68:
		grid.OverfitVerdict = "ROBUST ALPHA PLATEAU"
	case plateau >= 42:
		grid.OverfitVerdict = "MODERATE PARAMETER SENSITIVITY"
	default:
		grid.OverfitVerdict = "FRAGILE / OVERFIT CLIFF RISK"
	}
	return grid
}

func discoverSweepTargets(strat domain.QuantStrategy) []paramTarget {
	var out []paramTarget
	scan := func(expr string, inExit bool) {
		locs := dslNumberSpanRE.FindAllStringIndex(expr, -1)
		for _, loc := range locs {
			raw := expr[loc[0]:loc[1]]
			v, err := strconv.ParseFloat(raw, 64)
			if err != nil || v <= 0 {
				continue
			}
			isInt := !containsDot(raw) && v >= 3
			prefix := "Entry"
			if inExit {
				prefix = "Exit"
			}
			ctxStart := loc[0] - 10
			if ctxStart < 0 {
				ctxStart = 0
			}
			ctxSnippet := expr[ctxStart:loc[1]]
			out = append(out, paramTarget{
				inExit:  inExit,
				start:   loc[0],
				end:     loc[1],
				baseVal: v,
				isInt:   isInt,
				label:   fmt.Sprintf("%s %s", prefix, ctxSnippet),
			})
		}
	}
	scan(strat.EntryRule, false)
	scan(strat.ExitRule, true)
	if len(out) == 1 && strat.StopLossPct > 0 {
		out = append(out, paramTarget{
			inExit:  true,
			start:   -1,
			end:     -1,
			baseVal: strat.StopLossPct,
			isInt:   false,
			label:   "StopLoss%",
		})
	}
	return out
}

func buildParamGridValues(base float64, isInt bool) [5]float64 {
	mults := [5]float64{0.70, 0.85, 1.00, 1.15, 1.30}
	var vals [5]float64
	for i, m := range mults {
		v := base * m
		if isInt {
			iv := math.Round(v)
			if iv < 2 {
				iv = 2
			}
			// Ensure strictly increasing integer ticks
			if i > 0 && iv <= vals[i-1] {
				iv = vals[i-1] + 1
			}
			vals[i] = iv
		} else {
			vals[i] = math.Round(v*100.0) / 100.0
		}
	}
	return vals
}

func applyParamValues(strat domain.QuantStrategy, t1 paramTarget, v1 float64, t2 paramTarget, v2 float64) domain.QuantStrategy {
	cp := strat
	fmtVal := func(v float64, isInt bool) string {
		if isInt {
			return strconv.Itoa(int(math.Round(v)))
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	}

	if t2.start == -1 {
		// Second target is StopLossPct
		cp.StopLossPct = v2
		s1 := fmtVal(v1, t1.isInt)
		if !t1.inExit {
			cp.EntryRule = cp.EntryRule[:t1.start] + s1 + cp.EntryRule[t1.end:]
		} else {
			cp.ExitRule = cp.ExitRule[:t1.start] + s1 + cp.ExitRule[t1.end:]
		}
		return cp
	}

	// If both targets live in the same string, replace right-to-left so indices stay valid!
	if t1.inExit == t2.inExit {
		src := cp.EntryRule
		if t1.inExit {
			src = cp.ExitRule
		}
		s2 := fmtVal(v2, t2.isInt)
		s1 := fmtVal(v1, t1.isInt)
		patched := src[:t2.start] + s2 + src[t2.end:]
		patched = patched[:t1.start] + s1 + patched[t1.end:]
		if t1.inExit {
			cp.ExitRule = patched
		} else {
			cp.EntryRule = patched
		}
		return cp
	}

	// Different strings (t1 in EntryRule, t2 in ExitRule)
	cp.EntryRule = cp.EntryRule[:t1.start] + fmtVal(v1, t1.isInt) + cp.EntryRule[t1.end:]
	cp.ExitRule = cp.ExitRule[:t2.start] + fmtVal(v2, t2.isInt) + cp.ExitRule[t2.end:]
	return cp
}

func runCrossSectionUniverse(tr domain.TimeRange, strat domain.QuantStrategy, universeOHLCV map[string][]domain.OHLCVBar) CrossSectionReport {
	var rows []CrossSectionAssetRow
	dateRetSum := make(map[string]float64)
	dateBenchSum := make(map[string]float64)
	dateCounts := make(map[string]int)

	posSharpe := 0
	beatBench := 0
	sharpeSum := 0.0
	var alphas []float64

	for sym, bars := range universeOHLCV {
		if len(bars) < 35 {
			continue
		}
		bt, err := RunBacktest(sym, tr, strat, bars)
		if err != nil || len(bt.Curve) < 10 {
			continue
		}
		rows = append(rows, CrossSectionAssetRow{
			Symbol:        sym,
			ReturnPct:     bt.TotalReturnPct,
			BenchmarkPct:  bt.BenchmarkReturnPct,
			AlphaPct:      bt.AlphaPct,
			SharpeRatio:   bt.SharpeRatio,
			OOSSharpe:     bt.OutOfSampleSharpe,
			MaxDDPct:      bt.MaxDrawdownPct,
			WinRatePct:    bt.WinRatePct,
			Trades:        bt.TotalTrades,
			CurrentSignal: bt.CurrentSignal,
		})
		if bt.SharpeRatio > 0 {
			posSharpe++
		}
		if bt.AlphaPct > 0 {
			beatBench++
		}
		sharpeSum += bt.SharpeRatio
		alphas = append(alphas, bt.AlphaPct)

		for i := 1; i < len(bt.Curve); i++ {
			d := bt.Curve[i].DateStr
			if bt.Curve[i-1].Equity > 0 && bt.Curve[i-1].Benchmark > 0 {
				sr := (bt.Curve[i].Equity / bt.Curve[i-1].Equity) - 1.0
				br := (bt.Curve[i].Benchmark / bt.Curve[i-1].Benchmark) - 1.0
				dateRetSum[d] += sr
				dateBenchSum[d] += br
				dateCounts[d]++
			}
		}
	}

	if len(rows) == 0 {
		return CrossSectionReport{}
	}

	sort.Slice(rows, func(i, j int) bool {
		if rows[i].SharpeRatio != rows[j].SharpeRatio {
			return rows[i].SharpeRatio > rows[j].SharpeRatio
		}
		return rows[i].AlphaPct > rows[j].AlphaPct
	})
	sort.Float64s(alphas)

	// Equal-weight daily rebalanced multi-asset strategy book
	var dates []string
	for d, cnt := range dateCounts {
		if cnt >= 1 {
			dates = append(dates, d)
		}
	}
	sort.Strings(dates)

	bookRets := make([]float64, len(dates))
	eq := 1.0
	benchEq := 1.0
	peak := 1.0
	maxDD := 0.0
	for i, d := range dates {
		cnt := float64(dateCounts[d])
		r := dateRetSum[d] / cnt
		br := dateBenchSum[d] / cnt
		bookRets[i] = r
		eq *= (1.0 + r)
		benchEq *= (1.0 + br)
		if eq > peak {
			peak = eq
		}
		dd := ((eq - peak) / peak) * 100.0
		if dd < maxDD {
			maxDD = dd
		}
	}

	ewSharpe, ewSortino, _ := computeReturnRatios(bookRets)
	ewRet := (eq - 1.0) * 100.0
	ewBench := (benchEq - 1.0) * 100.0

	return CrossSectionReport{
		UniverseCount:        len(rows),
		PositiveSharpeCount:  posSharpe,
		BeatBenchmarkCount:   beatBench,
		HitRatePct:           safeVal((float64(beatBench) / float64(len(rows))) * 100.0),
		EqualWeightReturnPct: safeVal(ewRet),
		EqualWeightSharpe:    safeVal(ewSharpe),
		EqualWeightSortino:   safeVal(ewSortino),
		EqualWeightMaxDDPct:  safeVal(maxDD),
		EqualWeightAlphaPct:  safeVal(ewRet - ewBench),
		MeanAssetSharpe:      safeVal(sharpeSum / float64(len(rows))),
		MedianAssetAlphaPct:  safeVal(alphas[len(alphas)/2]),
		Assets:               rows,
	}
}

func meanAndStd(xs []float64) (mean, std float64) {
	n := len(xs)
	if n == 0 {
		return 0, 0
	}
	for _, x := range xs {
		mean += x
	}
	mean /= float64(n)
	if n < 2 {
		return mean, 0
	}
	sq := 0.0
	for _, x := range xs {
		d := x - mean
		sq += d * d
	}
	return mean, math.Sqrt(sq / float64(n-1))
}

func normalCDF(z float64) float64 {
	return 0.5 * (1.0 + math.Erf(z/math.Sqrt2))
}

func containsDot(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == '.' {
			return true
		}
	}
	return false
}

func clampIdx(idx, length int) int {
	if idx < 0 {
		return 0
	}
	if idx >= length {
		return length - 1
	}
	return idx
}
