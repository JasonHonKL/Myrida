package quant

import (
	"math"
	"sort"

	"github.com/JasonHonKL/Myrida/internal/domain"
)

type RiskContribution struct {
	Symbol               string  `json:"symbol"`
	Name                 string  `json:"name"`
	WeightPct            float64 `json:"weight_pct"`
	ValueBase            float64 `json:"value_base"`
	AnnVolPct            float64 `json:"ann_vol_pct"`
	BetaSPY              float64 `json:"beta_spy"`
	CorrSPY              float64 `json:"corr_spy"`
	RiskContributionPct  float64 `json:"risk_contribution_pct"`
	RiskContributionBase float64 `json:"risk_contribution_base"`
	ADVBase              float64 `json:"adv_base"`
	DaysToLiquidate      float64 `json:"days_to_liquidate"`
}

type FactorShock struct {
	Factor   string  `json:"factor"`
	ShockPct float64 `json:"shock_pct"`
}

type StressScenario struct {
	Name             string        `json:"name"`
	Description      string        `json:"description"`
	Shocks           []FactorShock `json:"shocks"`
	EstimatedPnLPct  float64       `json:"estimated_pnl_pct"`
	EstimatedPnLBase float64       `json:"estimated_pnl_base"`
}

type RiskDay struct {
	Date      string  `json:"date"`
	ReturnPct float64 `json:"return_pct"`
	PnLBase   float64 `json:"pnl_base"`
}

type FactorPnL struct {
	Factor           string  `json:"factor"`
	Beta             float64 `json:"beta"`
	FactorReturnPct  float64 `json:"factor_return_pct"`
	ContributionPct  float64 `json:"contribution_pct"`
	ContributionBase float64 `json:"contribution_base"`
}

type FactorPnLAttribution struct {
	HasData       bool        `json:"has_data"`
	TotalPnLPct   float64     `json:"total_pnl_pct"`
	TotalPnLBase  float64     `json:"total_pnl_base"`
	ExplainedPct  float64     `json:"explained_pct"`
	ExplainedBase float64     `json:"explained_base"`
	ResidualPct   float64     `json:"residual_pct"`
	ResidualBase  float64     `json:"residual_base"`
	Factors       []FactorPnL `json:"factors"`
}

type RiskAnalytics struct {
	HasData            bool                 `json:"has_data"`
	SampleDays         int                  `json:"sample_days"`
	ExAnteVolPct       float64              `json:"ex_ante_vol_pct"`
	TrackingErrorPct   float64              `json:"tracking_error_pct"`
	WorstDayPct        float64              `json:"worst_day_pct"`
	WorstDayDate       string               `json:"worst_day_date"`
	WorstDayBase       float64              `json:"worst_day_base"`
	BestDayPct         float64              `json:"best_day_pct"`
	BestDayDate        string               `json:"best_day_date"`
	BestDayBase        float64              `json:"best_day_base"`
	FactorBetas        map[string]float64   `json:"factor_betas"`
	FactorNames        []string             `json:"factor_names"`
	Contributions      []RiskContribution   `json:"contributions"`
	CorrelationSymbols []string             `json:"correlation_symbols"`
	CorrelationMatrix  [][]float64          `json:"correlation_matrix"`
	Scenarios          []StressScenario     `json:"scenarios"`
	WorstDays          []RiskDay            `json:"worst_days"`
	FactorPnL          FactorPnLAttribution `json:"factor_pnl"`
}

type riskAsset struct {
	symbol  string
	name    string
	weight  float64
	value   float64
	returns map[string]float64
	annVol  float64
	betaSPY float64
	corrSPY float64
}

var riskFactorOrder = []string{"SPY", "QQQ", "TLT", "GLD", "IWM"}

// ComputeRiskAnalytics builds ex-ante portfolio risk attribution from the same
// OHLCV cache used by the risk panel. It intentionally avoids a covariance
// library: the asset count is small and a transparent sample covariance is
// easier to audit for a local-first research terminal.
func ComputeRiskAnalytics(summary domain.PortfolioSummary, ohlcvMap map[string][]domain.OHLCVBar) RiskAnalytics {
	out := RiskAnalytics{
		FactorBetas: make(map[string]float64),
	}
	totalNW := summary.TotalNetWorth.InexactFloat64()
	if totalNW <= 0 || len(summary.Holdings) == 0 {
		return out
	}

	var assets []riskAsset
	for _, holding := range summary.Holdings {
		bars := ohlcvMap[holding.Symbol]
		if len(bars) < 20 {
			continue
		}
		returns := riskDailyReturns(bars)
		if len(returns) < 12 {
			continue
		}
		weight := holding.WeightNetWorth.InexactFloat64() / 100.0
		if weight <= 0 {
			continue
		}
		_, std := riskMeanStd(valuesOf(returns))
		assets = append(assets, riskAsset{
			symbol:  holding.Symbol,
			name:    holding.Name,
			weight:  weight,
			value:   holding.ValueBase.InexactFloat64(),
			returns: returns,
			annVol:  std * math.Sqrt(252) * 100.0,
		})
	}
	if len(assets) == 0 {
		return out
	}

	spyReturns := riskDailyReturns(ohlcvMap["SPY"])
	for i := range assets {
		xs, ys := alignReturns(spyReturns, assets[i].returns)
		if len(xs) >= 12 {
			assets[i].betaSPY, assets[i].corrSPY = riskBetaCorr(xs, ys)
		}
	}

	// Portfolio return series over the union of asset dates. Missing asset
	// returns on a date are treated as zero, matching the risk panel.
	portfolioReturns := make(map[string]float64)
	for _, asset := range assets {
		for date, value := range asset.returns {
			portfolioReturns[date] += asset.weight * value
		}
	}

	// Use the same 252-trading-day window as the headline risk panel so the
	// ex-ante vol, factor betas and stress tests describe the current regime.
	window := riskRecentDates(portfolioReturns, 252)
	if len(window) > 0 {
		for i := range assets {
			assets[i].returns = riskFilterReturns(assets[i].returns, window)
		}
		portfolioReturns = riskFilterReturns(portfolioReturns, window)
	}
	out.HasData = true
	out.SampleDays = len(portfolioReturns)

	var portValues []float64
	for _, value := range portfolioReturns {
		portValues = append(portValues, value)
	}
	_, portStd := riskMeanStd(portValues)
	if len(portValues) >= 10 && portStd > 0 {
		out.ExAnteVolPct = portStd * math.Sqrt(252) * 100.0
	}

	// Factor betas against liquid proxies.
	for _, factor := range riskFactorOrder {
		bars := ohlcvMap[factor]
		if len(bars) < 20 {
			continue
		}
		factorReturns := riskDailyReturns(bars)
		xs, ys := alignReturnMaps(factorReturns, portfolioReturns)
		if len(xs) >= 20 {
			beta, _ := riskBetaCorr(xs, ys)
			if !math.IsNaN(beta) {
				out.FactorBetas[factor] = beta
				out.FactorNames = append(out.FactorNames, factor)
			}
		}
	}

	// Tracking error vs SPY.
	if len(spyReturns) >= 20 {
		xs, ys := alignReturnMaps(spyReturns, portfolioReturns)
		if len(xs) >= 20 {
			diffs := make([]float64, 0, len(xs))
			for i := range xs {
				diffs = append(diffs, ys[i]-xs[i])
			}
			_, diffStd := riskMeanStd(diffs)
			out.TrackingErrorPct = diffStd * math.Sqrt(252) * 100.0
		}
	}

	// Worst and best days.
	type dayReturn struct {
		date string
		ret  float64
	}
	days := make([]dayReturn, 0, len(portfolioReturns))
	for date, ret := range portfolioReturns {
		days = append(days, dayReturn{date: date, ret: ret})
	}
	sort.Slice(days, func(i, j int) bool { return days[i].ret < days[j].ret })
	if len(days) > 0 {
		out.WorstDayPct = days[0].ret * 100.0
		out.WorstDayDate = days[0].date
		out.WorstDayBase = totalNW * days[0].ret
		last := days[len(days)-1]
		out.BestDayPct = last.ret * 100.0
		out.BestDayDate = last.date
		out.BestDayBase = totalNW * last.ret
		limit := minInt(5, len(days))
		for i := 0; i < limit; i++ {
			out.WorstDays = append(out.WorstDays, RiskDay{
				Date:      days[i].date,
				ReturnPct: days[i].ret * 100.0,
				PnLBase:   totalNW * days[i].ret,
			})
		}
	}

	// Covariance on the common date intersection for a PSD risk decomposition.
	commonDates := riskCommonDates(assets)
	if len(commonDates) >= 12 {
		n := len(assets)
		returns := make([][]float64, n)
		for i, asset := range assets {
			row := make([]float64, len(commonDates))
			for j, date := range commonDates {
				row[j] = asset.returns[date]
			}
			returns[i] = row
		}
		means := make([]float64, n)
		for i := range returns {
			means[i], _ = riskMeanStd(returns[i])
		}
		cov := make([][]float64, n)
		for i := 0; i < n; i++ {
			cov[i] = make([]float64, n)
			for j := 0; j < n; j++ {
				sum := 0.0
				for k := range commonDates {
					sum += (returns[i][k] - means[i]) * (returns[j][k] - means[j])
				}
				if len(commonDates) > 1 {
					cov[i][j] = sum / float64(len(commonDates)-1)
				}
			}
		}
		weights := make([]float64, n)
		for i := range assets {
			weights[i] = assets[i].weight
		}
		portfolioVar := 0.0
		for i := 0; i < n; i++ {
			for j := 0; j < n; j++ {
				portfolioVar += weights[i] * weights[j] * cov[i][j]
			}
		}
		if portfolioVar > 0 {
			portVolDaily := math.Sqrt(portfolioVar)
			annualVolBase := totalNW * portVolDaily * math.Sqrt(252)
			for i := range assets {
				marginal := 0.0
				for j := 0; j < n; j++ {
					marginal += cov[i][j] * weights[j]
				}
				marginal /= portVolDaily
				contribution := weights[i] * marginal / portVolDaily
				adv := riskAverageDollarVolume(ohlcvMap[assets[i].symbol])
				daysToLiquidate := 0.0
				if adv > 0 && assets[i].value > 0 {
					daysToLiquidate = assets[i].value / (adv * 0.20)
					if daysToLiquidate > 9999 {
						daysToLiquidate = 9999
					}
				}
				out.Contributions = append(out.Contributions, RiskContribution{
					Symbol:               assets[i].symbol,
					Name:                 assets[i].name,
					WeightPct:            assets[i].weight * 100.0,
					ValueBase:            assets[i].value,
					AnnVolPct:            assets[i].annVol,
					BetaSPY:              assets[i].betaSPY,
					CorrSPY:              assets[i].corrSPY,
					RiskContributionPct:  contribution * 100.0,
					RiskContributionBase: contribution * annualVolBase,
					ADVBase:              adv,
					DaysToLiquidate:      daysToLiquidate,
				})
			}
			sort.Slice(out.Contributions, func(i, j int) bool {
				return out.Contributions[i].RiskContributionPct > out.Contributions[j].RiskContributionPct
			})
		}
	}

	// Correlation matrix for the most material holdings plus SPY.
	matrixAssets := append([]riskAsset(nil), assets...)
	sort.Slice(matrixAssets, func(i, j int) bool { return matrixAssets[i].weight > matrixAssets[j].weight })
	if len(matrixAssets) > 8 {
		matrixAssets = matrixAssets[:8]
	}
	if len(spyReturns) >= 20 {
		hasSPY := false
		for _, asset := range matrixAssets {
			if asset.symbol == "SPY" {
				hasSPY = true
				break
			}
		}
		if !hasSPY && len(matrixAssets) < 9 {
			matrixAssets = append(matrixAssets, riskAsset{symbol: "SPY", name: "S&P 500", returns: spyReturns})
		}
	}
	if len(matrixAssets) > 1 {
		n := len(matrixAssets)
		matrix := make([][]float64, n)
		for i := range matrix {
			matrix[i] = make([]float64, n)
			matrix[i][i] = 1.0
			out.CorrelationSymbols = append(out.CorrelationSymbols, matrixAssets[i].symbol)
		}
		for i := 0; i < n; i++ {
			for j := i + 1; j < n; j++ {
				xs, ys := alignReturnMaps(matrixAssets[i].returns, matrixAssets[j].returns)
				if len(xs) >= 12 {
					_, corr := riskBetaCorr(xs, ys)
					matrix[i][j] = corr
					matrix[j][i] = corr
				}
			}
		}
		out.CorrelationMatrix = matrix
	}

	// Linear factor stress tests. These are transparent approximations, not
	// full revaluations; the UI labels them as such.
	scenarioSpecs := []struct {
		name        string
		description string
		shocks      map[string]float64
	}{
		{"Broad equity -5%", "SPY shock", map[string]float64{"SPY": -5}},
		{"Tech selloff -8%", "QQQ shock", map[string]float64{"QQQ": -8}},
		{"Rate shock +50bp", "TLT duration proxy -7%", map[string]float64{"TLT": -7}},
		{"Risk-off mix", "SPY -5%, QQQ -7%, TLT +2%, GLD +3%", map[string]float64{"SPY": -5, "QQQ": -7, "TLT": 2, "GLD": 3}},
		{"Melt-up", "SPY +4%, QQQ +6%, TLT -1%", map[string]float64{"SPY": 4, "QQQ": 6, "TLT": -1}},
	}
	for _, spec := range scenarioSpecs {
		scenario := StressScenario{Name: spec.name, Description: spec.description}
		pnlPct := 0.0
		for factor, shock := range spec.shocks {
			beta, ok := out.FactorBetas[factor]
			if !ok {
				continue
			}
			scenario.Shocks = append(scenario.Shocks, FactorShock{Factor: factor, ShockPct: shock})
			pnlPct += beta * shock
		}
		if len(scenario.Shocks) == 0 {
			continue
		}
		sort.Slice(scenario.Shocks, func(i, j int) bool { return scenario.Shocks[i].Factor < scenario.Shocks[j].Factor })
		scenario.EstimatedPnLPct = pnlPct
		scenario.EstimatedPnLBase = totalNW * pnlPct / 100.0
		out.Scenarios = append(out.Scenarios, scenario)
	}

	return out
}

// ComputeFactorPnL decomposes today's portfolio return into long-horizon factor
// betas times today's factor returns, leaving an idiosyncratic residual.
func ComputeFactorPnL(analytics RiskAnalytics, factorReturns map[string]float64, actualPct, actualBase, totalNW float64) FactorPnLAttribution {
	out := FactorPnLAttribution{
		HasData:      true,
		TotalPnLPct:  actualPct,
		TotalPnLBase: actualBase,
	}
	explained := 0.0
	for _, factor := range riskFactorOrder {
		beta, hasBeta := analytics.FactorBetas[factor]
		ret, hasReturn := factorReturns[factor]
		if !hasBeta || !hasReturn {
			continue
		}
		contribution := beta * ret
		explained += contribution
		out.Factors = append(out.Factors, FactorPnL{
			Factor:           factor,
			Beta:             beta,
			FactorReturnPct:  ret,
			ContributionPct:  contribution,
			ContributionBase: totalNW * contribution / 100.0,
		})
	}
	if len(out.Factors) == 0 {
		return FactorPnLAttribution{}
	}
	out.ExplainedPct = explained
	out.ExplainedBase = totalNW * explained / 100.0
	out.ResidualPct = actualPct - explained
	out.ResidualBase = actualBase - out.ExplainedBase
	return out
}

func riskRecentDates(returns map[string]float64, limit int) []string {
	dates := make([]string, 0, len(returns))
	for date := range returns {
		dates = append(dates, date)
	}
	sort.Strings(dates)
	if limit > 0 && len(dates) > limit {
		dates = dates[len(dates)-limit:]
	}
	return dates
}

func riskFilterReturns(returns map[string]float64, dates []string) map[string]float64 {
	filtered := make(map[string]float64, len(dates))
	for _, date := range dates {
		if value, ok := returns[date]; ok {
			filtered[date] = value
		}
	}
	return filtered
}

func riskDailyReturns(bars []domain.OHLCVBar) map[string]float64 {
	if len(bars) < 2 {
		return nil
	}
	returns := make(map[string]float64, len(bars)-1)
	for i := 1; i < len(bars); i++ {
		if bars[i-1].Close > 0 && bars[i].Close > 0 {
			returns[bars[i].Date] = (bars[i].Close / bars[i-1].Close) - 1.0
		}
	}
	return returns
}

func valuesOf(m map[string]float64) []float64 {
	out := make([]float64, 0, len(m))
	for _, value := range m {
		out = append(out, value)
	}
	return out
}

func riskMeanStd(values []float64) (mean, std float64) {
	if len(values) == 0 {
		return 0, 0
	}
	for _, value := range values {
		mean += value
	}
	mean /= float64(len(values))
	if len(values) > 1 {
		for _, value := range values {
			diff := value - mean
			std += diff * diff
		}
		std = math.Sqrt(std / float64(len(values)-1))
	}
	return mean, std
}

func alignReturns(a, b map[string]float64) ([]float64, []float64) {
	xs := make([]float64, 0, minInt(len(a), len(b)))
	ys := make([]float64, 0, minInt(len(a), len(b)))
	for date, av := range a {
		if bv, ok := b[date]; ok {
			xs = append(xs, av)
			ys = append(ys, bv)
		}
	}
	return xs, ys
}

func alignReturnMaps(a, b map[string]float64) ([]float64, []float64) {
	return alignReturns(a, b)
}

func riskBetaCorr(xs, ys []float64) (beta, corr float64) {
	if len(xs) < 2 || len(xs) != len(ys) {
		return 0, 0
	}
	mx, my := 0.0, 0.0
	for i := range xs {
		mx += xs[i]
		my += ys[i]
	}
	mx /= float64(len(xs))
	my /= float64(len(xs))
	cov, vx, vy := 0.0, 0.0, 0.0
	for i := range xs {
		dx := xs[i] - mx
		dy := ys[i] - my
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

func riskCommonDates(assets []riskAsset) []string {
	if len(assets) == 0 {
		return nil
	}
	counts := make(map[string]int)
	for date := range assets[0].returns {
		counts[date] = 1
	}
	for i := 1; i < len(assets); i++ {
		for date := range assets[i].returns {
			if counts[date] == i {
				counts[date] = i + 1
			}
		}
	}
	dates := make([]string, 0)
	for date, count := range counts {
		if count == len(assets) {
			dates = append(dates, date)
		}
	}
	sort.Strings(dates)
	return dates
}

func riskAverageDollarVolume(bars []domain.OHLCVBar) float64 {
	if len(bars) == 0 {
		return 0
	}
	start := len(bars) - 20
	if start < 0 {
		start = 0
	}
	total := 0.0
	count := 0
	for i := start; i < len(bars); i++ {
		total += bars[i].Volume * bars[i].Close
		count++
	}
	if count == 0 {
		return 0
	}
	return total / float64(count)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
