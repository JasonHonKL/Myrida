package quant

import (
	"math"

	"github.com/JasonHonKL/Myrida/internal/domain"
)

func nanSlice(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = math.NaN()
	}
	return out
}

func ExtractSeries(bars []domain.OHLCVBar, field string) []float64 {
	out := make([]float64, len(bars))
	for i, b := range bars {
		switch field {
		case "open":
			out[i] = b.Open
		case "high":
			out[i] = b.High
		case "low":
			out[i] = b.Low
		case "volume":
			out[i] = b.Volume
		default:
			out[i] = b.Close
		}
	}
	return out
}

func SMA(series []float64, period int) []float64 {
	n := len(series)
	out := nanSlice(n)
	if period <= 0 || n < period {
		return out
	}
	sum := 0.0
	nanCount := 0
	for i := 0; i < n; i++ {
		if math.IsNaN(series[i]) {
			nanCount++
		} else {
			sum += series[i]
		}
		if i >= period {
			old := series[i-period]
			if math.IsNaN(old) {
				nanCount--
			} else {
				sum -= old
			}
		}
		if i >= period-1 && nanCount == 0 {
			out[i] = sum / float64(period)
		}
	}
	return out
}

func EMA(series []float64, period int) []float64 {
	n := len(series)
	out := nanSlice(n)
	if period <= 0 || n < period {
		return out
	}
	k := 2.0 / float64(period+1)
	// Find first valid window of length `period` to seed EMA with SMA.
	validRun := 0
	sum := 0.0
	seeded := false
	for i := 0; i < n; i++ {
		v := series[i]
		if math.IsNaN(v) {
			if !seeded {
				validRun = 0
				sum = 0
			}
			continue
		}
		if !seeded {
			sum += v
			validRun++
			if validRun == period {
				out[i] = sum / float64(period)
				seeded = true
			}
		} else {
			prev := out[i-1]
			if math.IsNaN(prev) {
				out[i] = v
			} else {
				out[i] = v*k + prev*(1.0-k)
			}
		}
	}
	return out
}

// RSI computes Wilder's smoothed Relative Strength Index (0..100).
func RSI(closes []float64, period int) []float64 {
	n := len(closes)
	out := nanSlice(n)
	if period <= 0 || n <= period {
		return out
	}

	avgGain := 0.0
	avgLoss := 0.0
	for i := 1; i <= period; i++ {
		diff := closes[i] - closes[i-1]
		if diff > 0 {
			avgGain += diff
		} else {
			avgLoss -= diff
		}
	}
	avgGain /= float64(period)
	avgLoss /= float64(period)

	if avgLoss == 0 {
		out[period] = 100.0
	} else {
		rs := avgGain / avgLoss
		out[period] = 100.0 - (100.0 / (1.0 + rs))
	}

	p := float64(period)
	for i := period + 1; i < n; i++ {
		diff := closes[i] - closes[i-1]
		gain := 0.0
		loss := 0.0
		if diff > 0 {
			gain = diff
		} else {
			loss = -diff
		}
		avgGain = (avgGain*(p-1.0) + gain) / p
		avgLoss = (avgLoss*(p-1.0) + loss) / p
		if avgLoss == 0 {
			out[i] = 100.0
		} else {
			rs := avgGain / avgLoss
			out[i] = 100.0 - (100.0 / (1.0 + rs))
		}
	}
	return out
}

// ROC computes n-bar percentage rate of change: ((series[i] / series[i-period]) - 1) * 100.
func ROC(series []float64, period int) []float64 {
	n := len(series)
	out := nanSlice(n)
	if period <= 0 || n <= period {
		return out
	}
	for i := period; i < n; i++ {
		prev := series[i-period]
		curr := series[i]
		if !math.IsNaN(prev) && !math.IsNaN(curr) && prev != 0 {
			out[i] = ((curr / prev) - 1.0) * 100.0
		}
	}
	return out
}

func RollingStd(series []float64, period int) []float64 {
	n := len(series)
	out := nanSlice(n)
	if period <= 1 || n < period {
		return out
	}
	sma := SMA(series, period)
	for i := period - 1; i < n; i++ {
		mean := sma[i]
		if math.IsNaN(mean) {
			continue
		}
		sqSum := 0.0
		valid := true
		for j := i - period + 1; j <= i; j++ {
			if math.IsNaN(series[j]) {
				valid = false
				break
			}
			d := series[j] - mean
			sqSum += d * d
		}
		if valid {
			out[i] = math.Sqrt(sqSum / float64(period))
		}
	}
	return out
}

// AnnualizedVolatility computes rolling annualized return volatility (%) over `period` bars.
func AnnualizedVolatility(closes []float64, period int) []float64 {
	n := len(closes)
	out := nanSlice(n)
	if period <= 1 || n <= period {
		return out
	}
	rets := nanSlice(n)
	for i := 1; i < n; i++ {
		if closes[i-1] > 0 && closes[i] > 0 {
			rets[i] = (closes[i] / closes[i-1]) - 1.0
		}
	}
	std := RollingStd(rets, period)
	annFactor := math.Sqrt(252.0) * 100.0
	for i := range std {
		if !math.IsNaN(std[i]) {
			out[i] = std[i] * annFactor
		}
	}
	return out
}

func BollingerBands(closes []float64, period int, mult float64) (upper, mid, lower []float64) {
	n := len(closes)
	mid = SMA(closes, period)
	std := RollingStd(closes, period)
	upper = nanSlice(n)
	lower = nanSlice(n)
	for i := 0; i < n; i++ {
		if !math.IsNaN(mid[i]) && !math.IsNaN(std[i]) {
			upper[i] = mid[i] + mult*std[i]
			lower[i] = mid[i] - mult*std[i]
		}
	}
	return upper, mid, lower
}

func MACD(closes []float64, fast, slow, signal int) (macdLine, signalLine, hist []float64) {
	n := len(closes)
	macdLine = nanSlice(n)
	hist = nanSlice(n)
	emaFast := EMA(closes, fast)
	emaSlow := EMA(closes, slow)
	for i := 0; i < n; i++ {
		if !math.IsNaN(emaFast[i]) && !math.IsNaN(emaSlow[i]) {
			macdLine[i] = emaFast[i] - emaSlow[i]
		}
	}
	signalLine = EMA(macdLine, signal)
	for i := 0; i < n; i++ {
		if !math.IsNaN(macdLine[i]) && !math.IsNaN(signalLine[i]) {
			hist[i] = macdLine[i] - signalLine[i]
		}
	}
	return macdLine, signalLine, hist
}

func ATR(bars []domain.OHLCVBar, period int) []float64 {
	n := len(bars)
	if period <= 0 || n < period {
		return nanSlice(n)
	}
	tr := make([]float64, n)
	for i, b := range bars {
		hl := b.High - b.Low
		if i == 0 {
			tr[i] = hl
			continue
		}
		prevClose := bars[i-1].Close
		hc := math.Abs(b.High - prevClose)
		lc := math.Abs(b.Low - prevClose)
		tr[i] = math.Max(hl, math.Max(hc, lc))
	}
	return SMA(tr, period)
}

func Highest(series []float64, period int) []float64 {
	n := len(series)
	out := nanSlice(n)
	if period <= 0 || n < period {
		return out
	}
	for i := period - 1; i < n; i++ {
		mx := -math.MaxFloat64
		valid := true
		for j := i - period + 1; j <= i; j++ {
			if math.IsNaN(series[j]) {
				valid = false
				break
			}
			if series[j] > mx {
				mx = series[j]
			}
		}
		if valid {
			out[i] = mx
		}
	}
	return out
}

func Lowest(series []float64, period int) []float64 {
	n := len(series)
	out := nanSlice(n)
	if period <= 0 || n < period {
		return out
	}
	for i := period - 1; i < n; i++ {
		mn := math.MaxFloat64
		valid := true
		for j := i - period + 1; j <= i; j++ {
			if math.IsNaN(series[j]) {
				valid = false
				break
			}
			if series[j] < mn {
				mn = series[j]
			}
		}
		if valid {
			out[i] = mn
		}
	}
	return out
}

func Lag(series []float64, offset int) []float64 {
	n := len(series)
	out := nanSlice(n)
	if offset < 0 {
		return out
	}
	for i := offset; i < n; i++ {
		out[i] = series[i-offset]
	}
	return out
}
