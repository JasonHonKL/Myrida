package quant

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/JasonHonKL/Myrida/internal/domain"
)

type StrategyMatrixRow struct {
	StrategyID   int64   `json:"strategy_id"`
	StrategyName string  `json:"strategy_name"`
	LiveSignal   string  `json:"live_signal"`
	SignalRank   int     `json:"signal_rank"` // 3=BUY, 2=IN POS, 1=WAIT, 0=EXIT
	Return1YPct  float64 `json:"return_1y_pct"`
	Sharpe1Y     float64 `json:"sharpe_1y"`
	MaxDDPct     float64 `json:"max_dd_pct"`
	WinRatePct   float64 `json:"win_rate_pct"`
	Trades       int     `json:"trades"`
}

type SecurityDeepDive struct {
	Symbol           string              `json:"symbol"`
	Name             string              `json:"name"`
	Currency         string              `json:"currency"`
	Watchlisted      bool                `json:"watchlisted"`
	HasData          bool                `json:"has_data"`
	Range            domain.TimeRange    `json:"range"`
	Price            float64             `json:"price"`
	PrevClose        float64             `json:"prev_close"`
	DayChange        float64             `json:"day_change"`
	DayChangePct     float64             `json:"day_change_pct"`
	Open             float64             `json:"open"`
	High             float64             `json:"high"`
	Low              float64             `json:"low"`
	Volume           float64             `json:"volume"`
	AvgVolume20      float64             `json:"avg_volume_20"`
	RelativeVol      float64             `json:"relative_vol"`
	Low52W           float64             `json:"low_52w"`
	High52W          float64             `json:"high_52w"`
	PctIn52W         float64             `json:"pct_in_52w"`
	Ret5D            float64             `json:"ret_5d"`
	Ret1M            float64             `json:"ret_1m"`
	Ret3M            float64             `json:"ret_3m"`
	Ret6M            float64             `json:"ret_6m"`
	Ret1Y            float64             `json:"ret_1y"`
	Has3M            bool                `json:"has_3m"`
	Has6M            bool                `json:"has_6m"`
	Has1Y            bool                `json:"has_1y"`
	EMA12            float64             `json:"ema_12"`
	SMA20            float64             `json:"sma_20"`
	SMA50            float64             `json:"sma_50"`
	SMA200           float64             `json:"sma_200"`
	HasSMA50         bool                `json:"has_sma_50"`
	HasSMA200        bool                `json:"has_sma_200"`
	DistSMA20Pct     float64             `json:"dist_sma_20_pct"`
	DistSMA50Pct     float64             `json:"dist_sma_50_pct"`
	DistSMA200Pct    float64             `json:"dist_sma_200_pct"`
	RSI14            float64             `json:"rsi_14"`
	HasRSI           bool                `json:"has_rsi"`
	MACD             float64             `json:"macd"`
	MACDSignal       float64             `json:"macd_signal"`
	MACDHist         float64             `json:"macd_hist"`
	HasMACD          bool                `json:"has_macd"`
	BBUpper          float64             `json:"bb_upper"`
	BBMid            float64             `json:"bb_mid"`
	BBLower          float64             `json:"bb_lower"`
	BBPercentB       float64             `json:"bb_percent_b"`
	HasBB            bool                `json:"has_bb"`
	ATR14            float64             `json:"atr_14"`
	ATR14Pct         float64             `json:"atr_14_pct"`
	AnnVol20D        float64             `json:"ann_vol_20d"`
	AnnVol1Y         float64             `json:"ann_vol_1y"`
	Sharpe1Y         float64             `json:"sharpe_1y"`
	Sortino1Y        float64             `json:"sortino_1y"`
	MaxDD1Y          float64             `json:"max_dd_1y"`
	TrendRegime      string              `json:"trend_regime"`
	ConsensusVerdict string              `json:"consensus_verdict"`
	BullishCount     int                 `json:"bullish_count"`
	TotalStrategies  int                 `json:"total_strategies"`
	StrategyMatrix   []StrategyMatrixRow `json:"strategy_matrix"`
	ChartBars        []domain.OHLCVBar   `json:"chart_bars"`
	ChartSMA20       []float64           `json:"chart_sma_20"`
}

func BuildSecurityDeepDive(
	symbol string,
	chartRange domain.TimeRange,
	quote *domain.Quote,
	allBars []domain.OHLCVBar,
	strategies []domain.QuantStrategy,
	watchlisted bool,
) SecurityDeepDive {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	dd := SecurityDeepDive{
		Symbol:         sym,
		Name:           sym,
		Currency:       "USD",
		Watchlisted:    watchlisted,
		Range:          chartRange,
		TrendRegime:    "PENDING DATA",
		StrategyMatrix: []StrategyMatrixRow{},
		ChartBars:      []domain.OHLCVBar{},
		ChartSMA20:     []float64{},
	}
	for _, u := range domain.CuratedUniverse {
		if strings.EqualFold(u.Symbol, sym) {
			dd.Name = u.Name
			break
		}
	}
	if quote != nil {
		if quote.Name != "" {
			dd.Name = quote.Name
		}
		if quote.Currency != "" {
			dd.Currency = quote.Currency
		}
		if quote.Price.IsPositive() {
			dd.Price, _ = quote.Price.Float64()
			dd.PrevClose, _ = quote.PrevClose.Float64()
			if dd.PrevClose > 0 {
				dd.DayChange = dd.Price - dd.PrevClose
				dd.DayChangePct = (dd.DayChange / dd.PrevClose) * 100.0
			}
			dd.HasData = true
		}
	}

	n := len(allBars)
	if n == 0 {
		return dd
	}
	dd.HasData = true
	lastBar := allBars[n-1]
	dd.Open = lastBar.Open
	dd.High = lastBar.High
	dd.Low = lastBar.Low
	dd.Volume = lastBar.Volume
	if dd.Price <= 0 {
		dd.Price = lastBar.Close
		if n >= 2 && allBars[n-2].Close > 0 {
			dd.PrevClose = allBars[n-2].Close
			dd.DayChange = dd.Price - dd.PrevClose
			dd.DayChangePct = (dd.DayChange / dd.PrevClose) * 100.0
		}
	}

	closes := ExtractSeries(allBars, "close")
	vols := ExtractSeries(allBars, "volume")

	volSMA := SMA(vols, 20)
	if v20 := safeVal(volSMA[n-1]); v20 > 0 {
		dd.AvgVolume20 = v20
		if dd.Volume > 0 {
			dd.RelativeVol = dd.Volume / v20
		}
	}

	// 52-Week High / Low (~252 trading bars)
	start52 := 0
	if n > 252 {
		start52 = n - 252
	}
	lo52, hi52 := math.MaxFloat64, -math.MaxFloat64
	for i := start52; i < n; i++ {
		if allBars[i].Low > 0 && allBars[i].Low < lo52 {
			lo52 = allBars[i].Low
		}
		if allBars[i].High > hi52 {
			hi52 = allBars[i].High
		}
	}
	if dd.Price > hi52 {
		hi52 = dd.Price
	}
	if dd.Price > 0 && dd.Price < lo52 {
		lo52 = dd.Price
	}
	if hi52 > 0 && lo52 < math.MaxFloat64 {
		dd.Low52W = lo52
		dd.High52W = hi52
		if hi52 > lo52 {
			dd.PctIn52W = ((dd.Price - lo52) / (hi52 - lo52)) * 100.0
		} else {
			dd.PctIn52W = 50.0
		}
	}

	// Performance Ladder
	calcRet := func(lookback int) (float64, bool) {
		if n > lookback && closes[n-1-lookback] > 0 {
			return ((dd.Price / closes[n-1-lookback]) - 1.0) * 100.0, true
		}
		return 0, false
	}
	dd.Ret5D, _ = calcRet(5)
	if r1m, ok := calcRet(21); ok {
		dd.Ret1M = r1m
	} else if closes[0] > 0 {
		dd.Ret1M = ((dd.Price / closes[0]) - 1.0) * 100.0
	}
	dd.Ret3M, dd.Has3M = calcRet(63)
	dd.Ret6M, dd.Has6M = calcRet(126)
	if r1y, ok := calcRet(251); ok {
		dd.Ret1Y = r1y
		dd.Has1Y = true
	} else if n >= 180 && closes[0] > 0 {
		dd.Ret1Y = ((dd.Price / closes[0]) - 1.0) * 100.0
		dd.Has1Y = true
	}

	// Technicals
	ema12 := EMA(closes, 12)
	sma20 := SMA(closes, 20)
	sma50 := SMA(closes, 50)
	sma200 := SMA(closes, 200)
	dd.EMA12 = safeVal(ema12[n-1])
	dd.SMA20 = safeVal(sma20[n-1])
	if !math.IsNaN(sma50[n-1]) && sma50[n-1] > 0 {
		dd.SMA50 = sma50[n-1]
		dd.HasSMA50 = true
		dd.DistSMA50Pct = ((dd.Price / dd.SMA50) - 1.0) * 100.0
	}
	if !math.IsNaN(sma200[n-1]) && sma200[n-1] > 0 {
		dd.SMA200 = sma200[n-1]
		dd.HasSMA200 = true
		dd.DistSMA200Pct = ((dd.Price / dd.SMA200) - 1.0) * 100.0
	}
	if dd.SMA20 > 0 {
		dd.DistSMA20Pct = ((dd.Price / dd.SMA20) - 1.0) * 100.0
	}

	rsi := RSI(closes, 14)
	if !math.IsNaN(rsi[n-1]) {
		dd.RSI14 = rsi[n-1]
		dd.HasRSI = true
	}

	mLine, sLine, hLine := MACD(closes, 12, 26, 9)
	if !math.IsNaN(mLine[n-1]) && !math.IsNaN(sLine[n-1]) {
		dd.MACD = mLine[n-1]
		dd.MACDSignal = sLine[n-1]
		dd.MACDHist = safeVal(hLine[n-1])
		dd.HasMACD = true
	}

	bbUp, bbMid, bbLo := BollingerBands(closes, 20, 2.0)
	if !math.IsNaN(bbUp[n-1]) && !math.IsNaN(bbLo[n-1]) {
		dd.BBUpper = bbUp[n-1]
		dd.BBMid = safeVal(bbMid[n-1])
		dd.BBLower = bbLo[n-1]
		if dd.BBUpper > dd.BBLower {
			dd.BBPercentB = ((dd.Price - dd.BBLower) / (dd.BBUpper - dd.BBLower)) * 100.0
		}
		dd.HasBB = true
	}

	atr := ATR(allBars, 14)
	if v := safeVal(atr[n-1]); v > 0 {
		dd.ATR14 = v
		if dd.Price > 0 {
			dd.ATR14Pct = (v / dd.Price) * 100.0
		}
	}

	vol20 := AnnualizedVolatility(closes, 20)
	dd.AnnVol20D = safeVal(vol20[n-1])

	// 1Y Risk / Sharpe / MaxDD
	bars1Y := allBars[start52:]
	if len(bars1Y) >= 5 {
		rets := make([]float64, 0, len(bars1Y)-1)
		peak := bars1Y[0].Close
		maxDD := 0.0
		for i := 1; i < len(bars1Y); i++ {
			if bars1Y[i-1].Close > 0 {
				rets = append(rets, (bars1Y[i].Close/bars1Y[i-1].Close)-1.0)
			}
			if bars1Y[i].Close > peak {
				peak = bars1Y[i].Close
			}
			if peak > 0 {
				d := ((bars1Y[i].Close - peak) / peak) * 100.0
				if d < maxDD {
					maxDD = d
				}
			}
		}
		dd.Sharpe1Y, dd.Sortino1Y, dd.AnnVol1Y = computeReturnRatios(rets)
		dd.MaxDD1Y = maxDD
	}

	// Trend Regime summary
	switch {
	case dd.HasSMA200 && dd.HasSMA50 && dd.Price > dd.SMA20 && dd.SMA20 > dd.SMA50 && dd.SMA50 > dd.SMA200:
		dd.TrendRegime = "STAGE-2 FULL BULL STACK ↑↑"
	case dd.HasSMA50 && dd.Price > dd.SMA20 && dd.SMA20 > dd.SMA50:
		dd.TrendRegime = "BULLISH UPTREND ↑"
	case dd.HasSMA50 && dd.Price < dd.SMA20 && dd.Price > dd.SMA50:
		dd.TrendRegime = "UPTREND PULLBACK ↘"
	case dd.HasSMA50 && dd.Price > dd.SMA20 && dd.SMA20 <= dd.SMA50:
		dd.TrendRegime = "EARLY RECOVERY ↗"
	default:
		dd.TrendRegime = "BEARISH / BELOW MAs ↓"
	}

	// Multi-Strategy Signal Matrix across last ~252 bars
	bullish := 0
	for _, st := range strategies {
		bt, err := RunBacktest(sym, domain.Range1Y, st, bars1Y)
		if err != nil {
			continue
		}
		rank := 1
		sig := "· FLAT / WAIT"
		switch bt.CurrentSignal {
		case "★ BUY SIGNAL TODAY":
			rank = 3
			sig = "★ BUY ENTRY"
			bullish++
		case "↗ IN POSITION (HOLD)":
			rank = 2
			sig = "↗ LONG / HOLD"
			bullish++
		case "↘ EXIT SIGNAL TODAY":
			rank = 0
			sig = "↘ EXIT SIGNAL"
		}
		dd.StrategyMatrix = append(dd.StrategyMatrix, StrategyMatrixRow{
			StrategyID:   st.ID,
			StrategyName: st.Name,
			LiveSignal:   sig,
			SignalRank:   rank,
			Return1YPct:  bt.TotalReturnPct,
			Sharpe1Y:     bt.SharpeRatio,
			MaxDDPct:     bt.MaxDrawdownPct,
			WinRatePct:   bt.WinRatePct,
			Trades:       bt.TotalTrades,
		})
	}
	dd.BullishCount = bullish
	dd.TotalStrategies = len(dd.StrategyMatrix)
	if dd.TotalStrategies > 0 {
		ratio := float64(bullish) / float64(dd.TotalStrategies)
		switch {
		case ratio >= 0.66:
			dd.ConsensusVerdict = fmt.Sprintf("BULLISH CONSENSUS (%d/%d LONG)", bullish, dd.TotalStrategies)
		case ratio >= 0.34:
			dd.ConsensusVerdict = fmt.Sprintf("MIXED / SELECTIVE (%d/%d LONG)", bullish, dd.TotalStrategies)
		default:
			dd.ConsensusVerdict = fmt.Sprintf("DEFENSIVE / FLAT (%d/%d LONG)", bullish, dd.TotalStrategies)
		}
	}

	// Slice ChartBars + ChartSMA20 to requested chartRange
	cutoff := chartCutoffDate(allBars[n-1].Time, chartRange)
	startIdx := 0
	for i, b := range allBars {
		if !b.Time.Before(cutoff) {
			startIdx = i
			break
		}
	}
	dd.ChartBars = allBars[startIdx:]
	dd.ChartSMA20 = make([]float64, len(dd.ChartBars))
	for i := range dd.ChartBars {
		dd.ChartSMA20[i] = safeVal(sma20[startIdx+i])
	}

	return dd
}

func chartCutoffDate(anchor time.Time, tr domain.TimeRange) time.Time {
	if anchor.IsZero() {
		anchor = time.Now().UTC()
	}
	switch tr {
	case domain.Range1W:
		return anchor.AddDate(0, 0, -10)
	case domain.Range1M:
		return anchor.AddDate(0, -1, 0)
	case domain.Range2Y:
		return anchor.AddDate(-2, 0, 0)
	case domain.Range5Y, domain.RangeAll:
		return anchor.AddDate(-5, 0, 0)
	default: // Range1Y
		return anchor.AddDate(-1, 0, 0)
	}
}

func safeVal(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}
