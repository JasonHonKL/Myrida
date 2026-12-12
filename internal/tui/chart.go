package tui

import (
	"math"
	"strings"
	"time"

	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/JasonHonKL/Myrida/internal/quant"
	"github.com/NimbleMarkets/ntcharts/canvas/runes"
	"github.com/NimbleMarkets/ntcharts/linechart"
	"github.com/NimbleMarkets/ntcharts/linechart/timeserieslinechart"
	"github.com/charmbracelet/lipgloss"
	"github.com/shopspring/decimal"
)

func renderNetWorthChart(
	width, height int,
	series domain.HistorySeries,
	baseCurrency string,
	privacy bool,
	chartStyle string,
	hasAccounts bool,
	styles Styles,
) string {
	if width < 18 || height < 4 {
		return ""
	}
	if !hasAccounts || len(series.Points) == 0 {
		msg := lipgloss.JoinVertical(
			lipgloss.Center,
			styles.Accent.Render("No Accounts Recorded Yet"),
			"",
			styles.Secondary.Render("Press [D] to load the Demo Quant Portfolio  •  [a] to add your first Broker/Bank account"),
			styles.Muted.Render("Or press [3] Discover  •  [4] Quant Lab  •  [5] Quote <DES>  •  [/] Bloomberg <GO> Omnibox"),
		)
		return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, msg)
	}

	minVal := math.MaxFloat64
	maxVal := -math.MaxFloat64
	pts := make([]timeserieslinechart.TimePoint, 0, len(series.Points))

	for _, p := range series.Points {
		f, _ := p.Value.Float64()
		if f < minVal {
			minVal = f
		}
		if f > maxVal {
			maxVal = f
		}
		pts = append(pts, timeserieslinechart.TimePoint{
			Time:  p.Date,
			Value: f,
		})
	}

	if len(pts) == 1 {
		pts = append(pts, timeserieslinechart.TimePoint{
			Time:  pts[0].Time.Add(24 * time.Hour),
			Value: pts[0].Value,
		})
	}

	minVal, maxVal = padChartRange(minVal, maxVal)
	minTime := pts[0].Time
	maxTime := pts[len(pts)-1].Time
	if !maxTime.After(minTime) {
		maxTime = minTime.Add(24 * time.Hour)
	}

	yFmt := func(_ int, v float64) string {
		if privacy {
			return domain.CurrencySymbol(baseCurrency) + "****"
		}
		return domain.FormatCompactMoney(decimal.NewFromFloat(v), baseCurrency, false)
	}

	xFmt := func(_ int, v float64) string {
		t := time.Unix(int64(v), 0).UTC()
		switch series.Range {
		case domain.Range1Y, domain.Range2Y, domain.Range5Y, domain.RangeAll:
			return t.Format("Jan '06")
		default:
			return t.Format("Jan 02")
		}
	}

	lineColorStyle := styles.ChartLineUp
	if series.ChangeBase.IsNegative() {
		lineColorStyle = styles.ChartLineDown
	}

	xStep := 14
	if width < 56 {
		xStep = 18
	}
	yStep := 2
	if height >= 13 {
		yStep = 3
	}

	tslc := timeserieslinechart.New(
		width,
		height,
		timeserieslinechart.WithTimeRange(minTime, maxTime),
		timeserieslinechart.WithYRange(minVal, maxVal),
		timeserieslinechart.WithXYSteps(xStep, yStep),
		timeserieslinechart.WithAxesStyles(styles.ChartAxis, styles.ChartLabel),
		timeserieslinechart.WithXLabelFormatter(linechart.LabelFormatter(xFmt)),
		timeserieslinechart.WithYLabelFormatter(linechart.LabelFormatter(yFmt)),
		timeserieslinechart.WithStyle(lineColorStyle),
		timeserieslinechart.WithLineStyle(runes.ArcLineStyle),
	)

	for _, pt := range pts {
		tslc.Push(pt)
	}

	if strings.EqualFold(chartStyle, "arc") {
		tslc.Draw()
	} else {
		tslc.DrawBraille()
	}
	return tslc.View()
}

// renderBacktestEquityChart plots Strategy Equity vs Buy & Hold Benchmark side-by-side.
func renderBacktestEquityChart(
	width, height int,
	curve []quant.EquityPoint,
	chartStyle string,
	loading bool,
	errMsg string,
	styles Styles,
) string {
	if width < 18 || height < 4 {
		return ""
	}
	if errMsg != "" {
		return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, styles.ErrorText.Render("⚠ "+errMsg))
	}
	if len(curve) < 2 {
		label := "Press [r] to fetch historical OHLCV bars and run simulation."
		if loading {
			label = "↻ Server syncing historical daily OHLCV bars and simulating tearsheet..."
		}
		return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, styles.Muted.Render(label))
	}

	minVal := math.MaxFloat64
	maxVal := -math.MaxFloat64
	for _, pt := range curve {
		for _, v := range []float64{pt.Equity, pt.Benchmark} {
			if v < minVal {
				minVal = v
			}
			if v > maxVal {
				maxVal = v
			}
		}
	}
	minVal, maxVal = padChartRange(minVal, maxVal)

	minTime := curve[0].Date
	maxTime := curve[len(curve)-1].Date
	if !maxTime.After(minTime) {
		maxTime = minTime.Add(24 * time.Hour)
	}

	yFmt := func(_ int, v float64) string {
		return domain.FormatCompactMoney(decimal.NewFromFloat(v), "USD", false)
	}
	xFmt := func(_ int, v float64) string {
		t := time.Unix(int64(v), 0).UTC()
		return t.Format("Jan '06")
	}

	tslc := timeserieslinechart.New(
		width,
		height,
		timeserieslinechart.WithTimeRange(minTime, maxTime),
		timeserieslinechart.WithYRange(minVal, maxVal),
		timeserieslinechart.WithXYSteps(14, 2),
		timeserieslinechart.WithAxesStyles(styles.ChartAxis, styles.ChartLabel),
		timeserieslinechart.WithXLabelFormatter(linechart.LabelFormatter(xFmt)),
		timeserieslinechart.WithYLabelFormatter(linechart.LabelFormatter(yFmt)),
		timeserieslinechart.WithDataSetStyle("benchmark", styles.ChartLineBench),
		timeserieslinechart.WithDataSetStyle("strategy", styles.ChartLineStrat),
		timeserieslinechart.WithDataSetLineStyle("benchmark", runes.ThinLineStyle),
		timeserieslinechart.WithDataSetLineStyle("strategy", runes.ArcLineStyle),
	)

	for _, pt := range curve {
		tslc.PushDataSet("benchmark", timeserieslinechart.TimePoint{Time: pt.Date, Value: pt.Benchmark})
		tslc.PushDataSet("strategy", timeserieslinechart.TimePoint{Time: pt.Date, Value: pt.Equity})
	}

	if strings.EqualFold(chartStyle, "arc") {
		tslc.DrawDataSets([]string{"benchmark", "strategy"})
	} else {
		tslc.DrawBrailleDataSets([]string{"benchmark", "strategy"})
	}
	return tslc.View()
}

// renderSecurityPriceChart renders OHLC Candlesticks (when chartStyle == "candle")
// or Braille / Arc Price + SMA(20) overlay for Tab 5 Quote <DES>.
func renderSecurityPriceChart(
	width, height int,
	bars []domain.OHLCVBar,
	sma20 []float64,
	chartStyle string,
	currency string,
	loading bool,
	styles Styles,
) string {
	if width < 18 || height < 4 {
		return ""
	}
	if len(bars) < 2 {
		label := "Press [r] to sync OHLCV market bars."
		if loading {
			label = "↻ Fetching daily OHLCV bars from market feed..."
		}
		return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, styles.Muted.Render(label))
	}

	isCandle := strings.EqualFold(chartStyle, "candle")

	// For candlesticks, downsample cleanly if bars exceed graph columns so each candle is crisp.
	plotBars := bars
	plotSMA := sma20
	maxCandles := maxInt(20, width-12)
	if isCandle && len(bars) > maxCandles {
		plotBars = aggregateCandleBars(bars, maxCandles)
		plotSMA = nil
	}

	minVal := math.MaxFloat64
	maxVal := -math.MaxFloat64
	for i, b := range plotBars {
		lo := b.Low
		hi := b.High
		if !isCandle || lo <= 0 || hi <= 0 {
			lo = b.Close
			hi = b.Close
		}
		if lo < minVal {
			minVal = lo
		}
		if hi > maxVal {
			maxVal = hi
		}
		if i < len(plotSMA) && plotSMA[i] > 0 {
			if plotSMA[i] < minVal {
				minVal = plotSMA[i]
			}
			if plotSMA[i] > maxVal {
				maxVal = plotSMA[i]
			}
		}
	}
	minVal, maxVal = padChartRange(minVal, maxVal)

	minTime := plotBars[0].Time
	maxTime := plotBars[len(plotBars)-1].Time
	if minTime.IsZero() {
		minTime, _ = time.Parse("2006-01-02", plotBars[0].Date)
	}
	if maxTime.IsZero() {
		maxTime, _ = time.Parse("2006-01-02", plotBars[len(plotBars)-1].Date)
	}
	if !maxTime.After(minTime) {
		maxTime = minTime.Add(24 * time.Hour)
	}

	yFmt := func(_ int, v float64) string {
		return domain.FormatCompactMoney(decimal.NewFromFloat(v), currency, false)
	}
	spanDays := maxTime.Sub(minTime).Hours() / 24.0
	xFmt := func(_ int, v float64) string {
		t := time.Unix(int64(v), 0).UTC()
		if spanDays > 120 {
			return t.Format("Jan '06")
		}
		return t.Format("Jan 02")
	}

	upTrend := plotBars[len(plotBars)-1].Close >= plotBars[0].Close
	priceStyle := styles.ChartLineUp
	if !upTrend {
		priceStyle = styles.ChartLineDown
	}

	tslc := timeserieslinechart.New(
		width,
		height,
		timeserieslinechart.WithTimeRange(minTime, maxTime),
		timeserieslinechart.WithYRange(minVal, maxVal),
		timeserieslinechart.WithXYSteps(14, 2),
		timeserieslinechart.WithAxesStyles(styles.ChartAxis, styles.ChartLabel),
		timeserieslinechart.WithXLabelFormatter(linechart.LabelFormatter(xFmt)),
		timeserieslinechart.WithYLabelFormatter(linechart.LabelFormatter(yFmt)),
		timeserieslinechart.WithDataSetStyle("sma20", styles.ChartLineBench),
		timeserieslinechart.WithDataSetStyle("price", priceStyle),
		timeserieslinechart.WithDataSetLineStyle("sma20", runes.ThinLineStyle),
		timeserieslinechart.WithDataSetLineStyle("price", runes.ArcLineStyle),
	)

	if isCandle {
		for _, b := range plotBars {
			t := b.Time
			if t.IsZero() {
				t, _ = time.Parse("2006-01-02", b.Date)
			}
			tslc.PushDataSet("open", timeserieslinechart.TimePoint{Time: t, Value: b.Open})
			tslc.PushDataSet("high", timeserieslinechart.TimePoint{Time: t, Value: b.High})
			tslc.PushDataSet("low", timeserieslinechart.TimePoint{Time: t, Value: b.Low})
			tslc.PushDataSet("close", timeserieslinechart.TimePoint{Time: t, Value: b.Close})
		}
		tslc.DrawCandle("open", "high", "low", "close", styles.Positive, styles.Negative)
		return tslc.View()
	}

	datasets := []string{}
	hasSMA := false
	for i, b := range plotBars {
		t := b.Time
		if t.IsZero() {
			t, _ = time.Parse("2006-01-02", b.Date)
		}
		if i < len(plotSMA) && plotSMA[i] > 0 {
			tslc.PushDataSet("sma20", timeserieslinechart.TimePoint{Time: t, Value: plotSMA[i]})
			hasSMA = true
		}
		tslc.PushDataSet("price", timeserieslinechart.TimePoint{Time: t, Value: b.Close})
	}
	if hasSMA {
		datasets = append(datasets, "sma20")
	}
	datasets = append(datasets, "price")

	if strings.EqualFold(chartStyle, "arc") {
		tslc.DrawDataSets(datasets)
	} else {
		tslc.DrawBrailleDataSets(datasets)
	}
	return tslc.View()
}

func aggregateCandleBars(bars []domain.OHLCVBar, target int) []domain.OHLCVBar {
	if target <= 0 || len(bars) <= target {
		return bars
	}
	step := float64(len(bars)) / float64(target)
	out := make([]domain.OHLCVBar, 0, target)
	for bIdx := 0; bIdx < target; bIdx++ {
		start := int(math.Floor(float64(bIdx) * step))
		end := int(math.Floor(float64(bIdx+1) * step))
		if end <= start {
			end = start + 1
		}
		if end > len(bars) {
			end = len(bars)
		}
		chunk := bars[start:end]
		agg := chunk[0]
		agg.Close = chunk[len(chunk)-1].Close
		agg.Date = chunk[len(chunk)-1].Date
		agg.Time = chunk[len(chunk)-1].Time
		vol := 0.0
		for _, c := range chunk {
			if c.High > agg.High {
				agg.High = c.High
			}
			if c.Low > 0 && (agg.Low <= 0 || c.Low < agg.Low) {
				agg.Low = c.Low
			}
			vol += c.Volume
		}
		agg.Volume = vol
		out = append(out, agg)
	}
	return out
}

func padChartRange(minVal, maxVal float64) (float64, float64) {
	span := maxVal - minVal
	if span <= 1e-6 {
		pad := math.Max(math.Abs(maxVal)*0.02, 10.0)
		minVal = math.Max(0, minVal-pad)
		maxVal = maxVal + pad
	} else {
		pad := span * 0.08
		if minVal >= 0 && minVal-pad < 0 {
			minVal = 0
		} else {
			minVal -= pad
		}
		maxVal += pad
	}
	if maxVal <= minVal {
		maxVal = minVal + 10
	}
	return minVal, maxVal
}
