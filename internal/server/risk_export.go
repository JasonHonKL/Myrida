package server

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/JasonHonKL/Myrida/internal/portfolio"
	"github.com/JasonHonKL/Myrida/internal/quant"
)

func csvFloat(value float64) string {
	return strconv.FormatFloat(value, 'f', 4, 64)
}

func (s *Server) handleExportRiskCSV(w http.ResponseWriter, r *http.Request) {
	base := s.store.BaseCurrency()
	accounts, _ := s.store.ListAccounts()
	holdings, _ := s.store.ListHoldings()
	quotes, _ := s.store.GetQuotesMap()
	summary := portfolio.ComputeSummary(base, 0, accounts, holdings, quotes)

	symbols := make([]string, 0, len(holdings)+len(factorSymbols))
	seen := make(map[string]struct{})
	add := func(symbol string) {
		if symbol == "" {
			return
		}
		if _, ok := seen[symbol]; ok {
			return
		}
		seen[symbol] = struct{}{}
		symbols = append(symbols, symbol)
	}
	for _, holding := range holdings {
		add(holding.Symbol)
	}
	for _, factor := range factorSymbols {
		add(factor)
	}
	ohlcvMap, _ := s.store.GetOHLCVMap(symbols, "")
	analytics := quant.ComputeRiskAnalytics(summary, ohlcvMap)
	analytics.FactorPnL = quant.ComputeFactorPnL(
		analytics,
		factorDayReturns(quotes),
		summary.DayChangePct.InexactFloat64(),
		summary.DayChangeBase.InexactFloat64(),
		summary.TotalNetWorth.InexactFloat64(),
	)

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="myrida-risk-%s.csv"`, time.Now().Format("20060102")))
	w.Header().Set("Cache-Control", "no-store")
	writer := csv.NewWriter(w)
	write := func(row ...string) { _ = writer.Write(row) }

	write("Myrida Risk Report")
	write("Generated", time.Now().UTC().Format(time.RFC3339))
	write("Base currency", base)
	write("Net worth", csvFloat(summary.TotalNetWorth.InexactFloat64()))
	write("Day P&L", csvFloat(summary.DayChangeBase.InexactFloat64()))
	write("Day P&L %", csvFloat(summary.DayChangePct.InexactFloat64()))
	write("Cash %", csvFloat(summary.CashPct.InexactFloat64()))
	write("Ex-ante vol %", csvFloat(analytics.ExAnteVolPct))
	write("Tracking error %", csvFloat(analytics.TrackingErrorPct))
	write("Worst day %", csvFloat(analytics.WorstDayPct))
	write("Worst day date", analytics.WorstDayDate)
	write("Best day %", csvFloat(analytics.BestDayPct))
	write("Best day date", analytics.BestDayDate)
	write("Sample days", strconv.Itoa(analytics.SampleDays))
	write()

	write("Risk Attribution")
	write("Symbol", "Name", "Weight %", "Ann Vol %", "Beta SPY", "Corr SPY", "Risk Contribution %", "Risk Contribution $", "ADV $", "Days to Liquidate")
	for _, row := range analytics.Contributions {
		write(row.Symbol, row.Name, csvFloat(row.WeightPct), csvFloat(row.AnnVolPct), csvFloat(row.BetaSPY), csvFloat(row.CorrSPY), csvFloat(row.RiskContributionPct), csvFloat(row.RiskContributionBase), csvFloat(row.ADVBase), csvFloat(row.DaysToLiquidate))
	}
	write()

	write("Factor Exposure")
	write("Factor", "Beta")
	for _, factor := range factorSymbols {
		if beta, ok := analytics.FactorBetas[factor]; ok {
			write(factor, csvFloat(beta))
		}
	}
	write()

	write("Factor P&L Attribution")
	if analytics.FactorPnL.HasData {
		write("Factor", "Beta", "Factor Return %", "Contribution %", "Contribution $")
		for _, row := range analytics.FactorPnL.Factors {
			write(row.Factor, csvFloat(row.Beta), csvFloat(row.FactorReturnPct), csvFloat(row.ContributionPct), csvFloat(row.ContributionBase))
		}
		write("Explained", "", "", csvFloat(analytics.FactorPnL.ExplainedPct), csvFloat(analytics.FactorPnL.ExplainedBase))
		write("Residual", "", "", csvFloat(analytics.FactorPnL.ResidualPct), csvFloat(analytics.FactorPnL.ResidualBase))
		write("Total", "", "", csvFloat(analytics.FactorPnL.TotalPnLPct), csvFloat(analytics.FactorPnL.TotalPnLBase))
	} else {
		write("Unavailable")
	}
	write()

	write("Stress Scenarios")
	write("Scenario", "Description", "Estimated P&L %", "Estimated P&L")
	for _, scenario := range analytics.Scenarios {
		write(scenario.Name, scenario.Description, csvFloat(scenario.EstimatedPnLPct), csvFloat(scenario.EstimatedPnLBase))
	}
	write()

	write("Worst Sessions")
	write("Date", "Return %", "P&L")
	for _, day := range analytics.WorstDays {
		write(day.Date, csvFloat(day.ReturnPct), csvFloat(day.PnLBase))
	}
	writer.Flush()
}
