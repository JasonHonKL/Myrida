package quant

import (
	"encoding/json"
	"testing"

	"github.com/JasonHonKL/Myrida/internal/domain"
)

func TestRunQuantSessionRenaissanceSuite(t *testing.T) {
	barsNVDA := syntheticBars(280)
	barsMSFT := syntheticBars(280)
	barsSPY := syntheticBars(280)

	strat := domain.DefaultQuantStrategies()[0]
	universe := map[string][]domain.OHLCVBar{
		"NVDA": barsNVDA,
		"MSFT": barsMSFT,
		"SPY":  barsSPY,
	}

	rep := RunQuantSession("NVDA", domain.Range1Y, strat, barsNVDA, nil, universe)
	if rep.Symbol != "NVDA" {
		t.Fatalf("expected NVDA, got %s", rep.Symbol)
	}
	if len(rep.Monthly) == 0 {
		t.Fatalf("expected monthly return matrix rows")
	}
	if rep.MonteCarlo.Paths != 240 || rep.MonteCarlo.P95ReturnPct < rep.MonteCarlo.P05ReturnPct {
		t.Fatalf("unexpected Monte Carlo output: %+v", rep.MonteCarlo)
	}
	if !rep.Sweep.Available || rep.Sweep.BestSharpe <= -900 {
		t.Fatalf("expected 5x5 parameter sweep grid, got %+v", rep.Sweep)
	}
	if rep.CrossSection.UniverseCount != 3 || len(rep.CrossSection.Assets) != 3 {
		t.Fatalf("expected 3 cross-section universe assets, got %+v", rep.CrossSection)
	}
	if _, err := json.Marshal(rep); err != nil {
		t.Fatalf("QuantSessionReport failed JSON marshal (NaN/Inf check): %v", err)
	}
}
