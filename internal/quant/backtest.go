package quant

import (
	"fmt"
	"math"
	"time"

	"github.com/JasonHonKL/Myrida/internal/domain"
)

type EquityPoint struct {
	Date      time.Time
	DateStr   string
	Equity    float64
	Benchmark float64
	Drawdown  float64 // negative percentage, e.g. -8.5
}

type TradeRecord struct {
	EntryDate  string
	ExitDate   string
	BarsHeld   int
	EntryPrice float64
	ExitPrice  float64
	Shares     float64
	ReturnPct  float64
	NetPnL     float64
	Reason     string
	IsOpen     bool
}

type BacktestResult struct {
	Symbol             string
	Strategy           domain.QuantStrategy
	Range              domain.TimeRange
	StartDate          string
	EndDate            string
	BarCount           int
	InitialCapital     float64
	FinalEquity        float64
	BenchmarkFinal     float64
	NetProfit          float64
	TotalReturnPct     float64
	BenchmarkReturnPct float64
	AlphaPct           float64
	CAGRPct            float64
	BenchmarkCAGRPct   float64
	SharpeRatio        float64
	BenchmarkSharpe    float64
	SortinoRatio       float64
	CalmarRatio        float64
	MaxDrawdownPct     float64 // e.g. -14.25
	BenchmarkMaxDDPct  float64
	MaxDDDurationDays  int
	AnnualVolPct       float64
	ExposurePct        float64
	TotalTrades        int
	WinCount           int
	LossCount          int
	WinRatePct         float64
	ProfitFactor       float64
	AvgTradePct        float64
	BestTradePct       float64
	WorstTradePct      float64
	PayoffRatio        float64
	ExpectancyPct      float64
	KellyPct           float64
	UlcerIndex         float64
	MaxConsecWins      int
	MaxConsecLosses    int
	InSampleSharpe     float64
	OutOfSampleSharpe  float64
	OutOfSampleRetPct  float64
	CurrentSignal      string
	Curve              []EquityPoint
	Trades             []TradeRecord
}

// RunBacktest executes a zero-lookahead daily OHLCV simulation:
// Signals evaluated on bar t close execute at bar t+1 open (with fee_bps slippage/commission),
// while stop-loss and take-profit levels check intraday High/Low with realistic open-gap handling.
func RunBacktest(symbol string, tr domain.TimeRange, strat domain.QuantStrategy, bars []domain.OHLCVBar) (BacktestResult, error) {
	if len(bars) < 5 {
		return BacktestResult{}, fmt.Errorf("need at least 5 daily OHLCV bars for %s (got %d)", symbol, len(bars))
	}
	entryMask, err := EvalBooleanRule(strat.EntryRule, bars)
	if err != nil {
		return BacktestResult{}, fmt.Errorf("entry rule error: %w", err)
	}
	exitMask, err := EvalBooleanRule(strat.ExitRule, bars)
	if err != nil {
		return BacktestResult{}, fmt.Errorf("exit rule error: %w", err)
	}

	cap0 := strat.InitialCapital
	if cap0 <= 0 {
		cap0 = 10000
	}
	feeRate := math.Max(0, strat.FeeBps) / 10000.0

	// Buy & Hold benchmark enters at bar 0 open (or close if open <= 0).
	benchEntryPx := bars[0].Open
	if benchEntryPx <= 0 {
		benchEntryPx = bars[0].Close
	}
	benchShares := (cap0 * (1.0 - feeRate)) / benchEntryPx

	cash := cap0
	inPos := false
	var (
		posShares    float64
		posEntryPx   float64
		posEntryCost float64 // capital committed before entry fee
		posEntryIdx  int
		posEntryDate string
	)

	pendingEntry := false
	pendingExit := false

	n := len(bars)
	curve := make([]EquityPoint, n)
	var trades []TradeRecord
	barsInMarket := 0

	peakEq := cap0
	maxDD := 0.0
	ddStartIdx := 0
	maxDDDays := 0

	benchPeak := cap0
	benchMaxDD := 0.0

	closePosition := func(idx int, fillPrice float64, reason string, isOpen bool) {
		grossProceeds := posShares * fillPrice
		netProceeds := grossProceeds * (1.0 - feeRate)
		if isOpen {
			// Mark-to-market open position without double-charging exit fee yet, or include estimated exit fee.
			netProceeds = grossProceeds
		} else {
			cash += netProceeds
		}
		pnl := netProceeds - posEntryCost
		retPct := 0.0
		if posEntryCost > 0 {
			retPct = (pnl / posEntryCost) * 100.0
		}
		trades = append(trades, TradeRecord{
			EntryDate:  posEntryDate,
			ExitDate:   bars[idx].Date,
			BarsHeld:   idx - posEntryIdx + 1,
			EntryPrice: posEntryPx,
			ExitPrice:  fillPrice,
			Shares:     posShares,
			ReturnPct:  retPct,
			NetPnL:     pnl,
			Reason:     reason,
			IsOpen:     isOpen,
		})
		if !isOpen {
			inPos = false
			posShares = 0
		}
	}

	for i := 0; i < n; i++ {
		b := bars[i]
		openPx := b.Open
		if openPx <= 0 {
			openPx = b.Close
		}

		// 1. Execute pending next-bar-open orders from bar i-1 close signal.
		if inPos && pendingExit {
			closePosition(i, openPx, "Exit Rule", false)
			pendingExit = false
			pendingEntry = false
		} else if !inPos && pendingEntry && cash > 0 {
			posEntryCost = cash
			netInvested := cash * (1.0 - feeRate)
			posShares = netInvested / openPx
			posEntryPx = openPx
			posEntryIdx = i
			posEntryDate = b.Date
			cash = 0
			inPos = true
			pendingEntry = false
		}

		// 2. Check intraday Stop-Loss & Take-Profit if currently in position.
		if inPos {
			if strat.StopLossPct > 0 {
				stopPx := posEntryPx * (1.0 - strat.StopLossPct/100.0)
				if b.Low <= stopPx {
					fill := stopPx
					if openPx < stopPx {
						fill = openPx // realistic gap-down fill
					}
					closePosition(i, fill, fmt.Sprintf("Stop -%.1f%%", strat.StopLossPct), false)
				}
			}
		}
		if inPos {
			if strat.TakeProfitPct > 0 {
				tpPx := posEntryPx * (1.0 + strat.TakeProfitPct/100.0)
				if b.High >= tpPx {
					fill := tpPx
					if openPx > tpPx {
						fill = openPx // gap-up fill
					}
					closePosition(i, fill, fmt.Sprintf("Target +%.1f%%", strat.TakeProfitPct), false)
				}
			}
		}

		if inPos {
			barsInMarket++
		}

		// 3. Mark-to-market daily equity & benchmark at Close.
		eq := cash
		if inPos {
			eq += posShares * b.Close
		}
		benchEq := benchShares * b.Close

		if eq > peakEq {
			peakEq = eq
			ddStartIdx = i
		}
		dd := 0.0
		if peakEq > 0 {
			dd = ((eq - peakEq) / peakEq) * 100.0
			if dd < maxDD {
				maxDD = dd
			}
			if dd < 0 {
				dur := int(b.Time.Sub(bars[ddStartIdx].Time).Hours() / 24)
				if dur > maxDDDays {
					maxDDDays = dur
				}
			}
		}

		if benchEq > benchPeak {
			benchPeak = benchEq
		}
		if benchPeak > 0 {
			bdd := ((benchEq - benchPeak) / benchPeak) * 100.0
			if bdd < benchMaxDD {
				benchMaxDD = bdd
			}
		}

		t := b.Time
		if t.IsZero() {
			t, _ = time.Parse("2006-01-02", b.Date)
		}
		curve[i] = EquityPoint{
			Date:      t,
			DateStr:   b.Date,
			Equity:    eq,
			Benchmark: benchEq,
			Drawdown:  dd,
		}

		// 4. Queue close-of-bar signal for bar i+1 open.
		if inPos {
			if exitMask[i] {
				pendingExit = true
			}
		} else {
			if entryMask[i] {
				pendingEntry = true
			}
		}
	}

	// Determine live signal on latest bar.
	lastIdx := n - 1
	currentSig := "FLAT / WAIT"
	switch {
	case !inPos && entryMask[lastIdx]:
		currentSig = "★ BUY SIGNAL TODAY"
	case inPos && exitMask[lastIdx]:
		currentSig = "↘ EXIT SIGNAL TODAY"
	case inPos:
		currentSig = "↗ IN POSITION (HOLD)"
	}

	// Record open position at end of window for transparency in trade log.
	if inPos {
		closePosition(lastIdx, bars[lastIdx].Close, "Open Position", true)
	}

	finalEq := curve[lastIdx].Equity
	benchFinal := curve[lastIdx].Benchmark
	totRet := ((finalEq / cap0) - 1.0) * 100.0
	benchRet := ((benchFinal / cap0) - 1.0) * 100.0

	years := bars[lastIdx].Time.Sub(bars[0].Time).Hours() / (24.0 * 365.25)
	if years <= 0 {
		years = float64(n) / 252.0
	}
	cagr := 0.0
	if years > 0 && finalEq > 0 {
		cagr = (math.Pow(finalEq/cap0, 1.0/years) - 1.0) * 100.0
	}
	benchCAGR := 0.0
	if years > 0 && benchFinal > 0 {
		benchCAGR = (math.Pow(benchFinal/cap0, 1.0/years) - 1.0) * 100.0
	}

	// Daily return statistics for Sharpe, Sortino, and Annualized Volatility.
	stratRets := make([]float64, 0, n-1)
	benchRets := make([]float64, 0, n-1)
	for i := 1; i < n; i++ {
		if curve[i-1].Equity > 0 {
			stratRets = append(stratRets, (curve[i].Equity/curve[i-1].Equity)-1.0)
		}
		if curve[i-1].Benchmark > 0 {
			benchRets = append(benchRets, (curve[i].Benchmark/curve[i-1].Benchmark)-1.0)
		}
	}

	sharpe, sortino, annVol := computeReturnRatios(stratRets)
	benchSharpe, _, _ := computeReturnRatios(benchRets)

	calmar := 0.0
	if maxDD < -1e-6 {
		calmar = cagr / math.Abs(maxDD)
	}

	// Walk-forward 70% In-Sample / 30% Out-of-Sample check to detect overfitting.
	isSharpe, oosSharpe, oosRet := 0.0, 0.0, 0.0
	if len(stratRets) >= 20 {
		split := int(float64(len(stratRets)) * 0.70)
		if split >= 5 && len(stratRets)-split >= 5 {
			isSharpe, _, _ = computeReturnRatios(stratRets[:split])
			oosSharpe, _, _ = computeReturnRatios(stratRets[split:])
			oosStartEq := curve[split].Equity
			if oosStartEq > 0 {
				oosRet = ((finalEq / oosStartEq) - 1.0) * 100.0
			}
		}
	}

	// Ulcer Index (RMS of percentage drawdowns across curve).
	ddSqSum := 0.0
	for _, pt := range curve {
		ddSqSum += pt.Drawdown * pt.Drawdown
	}
	ulcerIdx := math.Sqrt(ddSqSum / float64(len(curve)))

	// Trade statistics.
	wins, losses := 0, 0
	grossWin, grossLoss := 0.0, 0.0
	winPctSum, lossPctSum := 0.0, 0.0
	sumRet := 0.0
	bestRet, worstRet := 0.0, 0.0
	curWins, curLosses, maxWins, maxLosses := 0, 0, 0, 0
	for i, trd := range trades {
		sumRet += trd.ReturnPct
		if i == 0 || trd.ReturnPct > bestRet {
			bestRet = trd.ReturnPct
		}
		if i == 0 || trd.ReturnPct < worstRet {
			worstRet = trd.ReturnPct
		}
		if trd.NetPnL > 0 {
			wins++
			grossWin += trd.NetPnL
			winPctSum += trd.ReturnPct
			curWins++
			curLosses = 0
			if curWins > maxWins {
				maxWins = curWins
			}
		} else if trd.NetPnL < 0 {
			losses++
			grossLoss += math.Abs(trd.NetPnL)
			lossPctSum += math.Abs(trd.ReturnPct)
			curLosses++
			curWins = 0
			if curLosses > maxLosses {
				maxLosses = curLosses
			}
		}
	}

	winRate := 0.0
	avgTrade := 0.0
	if len(trades) > 0 {
		winRate = (float64(wins) / float64(len(trades))) * 100.0
		avgTrade = sumRet / float64(len(trades))
	}
	avgWinPct := 0.0
	if wins > 0 {
		avgWinPct = winPctSum / float64(wins)
	}
	avgLossPct := 0.0
	if losses > 0 {
		avgLossPct = lossPctSum / float64(losses)
	}
	payoffRatio := 0.0
	if avgLossPct > 1e-6 {
		payoffRatio = avgWinPct / avgLossPct
	} else if avgWinPct > 0 {
		payoffRatio = 9.99
	}
	wProb := winRate / 100.0
	expectancyPct := wProb*avgWinPct - (1.0-wProb)*avgLossPct
	kellyPct := 0.0
	if payoffRatio > 1e-6 {
		k := (wProb - (1.0-wProb)/payoffRatio) * 100.0
		kellyPct = math.Max(0, math.Min(100, k))
	}

	profitFactor := 0.0
	if grossLoss > 0 {
		profitFactor = grossWin / grossLoss
	} else if grossWin > 0 {
		profitFactor = 99.99
	}

	exposure := (float64(barsInMarket) / float64(n)) * 100.0

	return BacktestResult{
		Symbol:             symbol,
		Strategy:           strat,
		Range:              tr,
		StartDate:          bars[0].Date,
		EndDate:            bars[lastIdx].Date,
		BarCount:           n,
		InitialCapital:     safeVal(cap0),
		FinalEquity:        safeVal(finalEq),
		BenchmarkFinal:     safeVal(benchFinal),
		NetProfit:          safeVal(finalEq - cap0),
		TotalReturnPct:     safeVal(totRet),
		BenchmarkReturnPct: safeVal(benchRet),
		AlphaPct:           safeVal(totRet - benchRet),
		CAGRPct:            safeVal(cagr),
		BenchmarkCAGRPct:   safeVal(benchCAGR),
		SharpeRatio:        safeVal(sharpe),
		BenchmarkSharpe:    safeVal(benchSharpe),
		SortinoRatio:       safeVal(sortino),
		CalmarRatio:        safeVal(calmar),
		MaxDrawdownPct:     safeVal(maxDD),
		BenchmarkMaxDDPct:  safeVal(benchMaxDD),
		MaxDDDurationDays:  maxDDDays,
		AnnualVolPct:       safeVal(annVol),
		ExposurePct:        safeVal(exposure),
		TotalTrades:        len(trades),
		WinCount:           wins,
		LossCount:          losses,
		WinRatePct:         safeVal(winRate),
		ProfitFactor:       safeVal(profitFactor),
		AvgTradePct:        safeVal(avgTrade),
		BestTradePct:       safeVal(bestRet),
		WorstTradePct:      safeVal(worstRet),
		PayoffRatio:        safeVal(payoffRatio),
		ExpectancyPct:      safeVal(expectancyPct),
		KellyPct:           safeVal(kellyPct),
		UlcerIndex:         safeVal(ulcerIdx),
		MaxConsecWins:      maxWins,
		MaxConsecLosses:    maxLosses,
		InSampleSharpe:     safeVal(isSharpe),
		OutOfSampleSharpe:  safeVal(oosSharpe),
		OutOfSampleRetPct:  safeVal(oosRet),
		CurrentSignal:      currentSig,
		Curve:              curve,
		Trades:             trades,
	}, nil
}

func computeReturnRatios(dailyRets []float64) (sharpe, sortino, annVolPct float64) {
	m := len(dailyRets)
	if m < 2 {
		return 0, 0, 0
	}
	// Daily risk-free rate (~3.5% annual -> 0.035 / 252).
	rfDaily := 0.035 / 252.0
	mean := 0.0
	for _, r := range dailyRets {
		mean += r
	}
	mean /= float64(m)

	varSum := 0.0
	downsideSum := 0.0
	for _, r := range dailyRets {
		d := r - mean
		varSum += d * d
		diffRF := r - rfDaily
		if diffRF < 0 {
			downsideSum += diffRF * diffRF
		}
	}
	std := math.Sqrt(varSum / float64(m-1))
	downDev := math.Sqrt(downsideSum / float64(m))

	annVolPct = std * math.Sqrt(252.0) * 100.0
	if std > 1e-12 {
		sharpe = ((mean - rfDaily) / std) * math.Sqrt(252.0)
	}
	if downDev > 1e-12 {
		sortino = ((mean - rfDaily) / downDev) * math.Sqrt(252.0)
	}
	return sharpe, sortino, annVolPct
}
