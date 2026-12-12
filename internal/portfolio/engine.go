package portfolio

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/JasonHonKL/Myrida/internal/market"
	"github.com/shopspring/decimal"
)

var hundred = decimal.NewFromInt(100)

type snapshotPayload struct {
	Accounts map[string]string `json:"accounts"`
}

// RequiredMarketSymbols returns all unique stock tickers and FX pair tickers needed to value
// the given accounts and holdings in baseCurrency.
func RequiredMarketSymbols(
	baseCurrency string,
	accounts []domain.Account,
	holdings []domain.Holding,
	cachedQuotes map[string]domain.Quote,
) []string {
	base := strings.ToUpper(strings.TrimSpace(baseCurrency))
	if base == "" {
		base = "USD"
	}
	seen := make(map[string]struct{})
	add := func(sym string) {
		sym = strings.ToUpper(strings.TrimSpace(sym))
		if sym == "" {
			return
		}
		seen[sym] = struct{}{}
	}

	for _, a := range accounts {
		if fx := market.FXSymbol(a.Currency, base); fx != "" {
			add(fx)
		}
	}

	// US stocks default to USD quote currency before first quote fetch,
	// and once cached we also request their exact quote currency FX pair if non-base.
	if fx := market.FXSymbol("USD", base); fx != "" && len(holdings) > 0 {
		add(fx)
	}
	for _, h := range holdings {
		add(h.Symbol)
		if q, ok := cachedQuotes[strings.ToUpper(h.Symbol)]; ok && q.Currency != "" {
			if fx := market.FXSymbol(q.Currency, base); fx != "" {
				add(fx)
			}
		}
	}

	out := make([]string, 0, len(seen))
	for sym := range seen {
		out = append(out, sym)
	}
	sort.Strings(out)
	return out
}

// ComputeSummary calculates exact multi-currency valuations, weights, day change, and unrealized P&L.
func ComputeSummary(
	baseCurrency string,
	filterAccountID int64,
	accounts []domain.Account,
	holdings []domain.Holding,
	quotes map[string]domain.Quote,
) domain.PortfolioSummary {
	base := strings.ToUpper(strings.TrimSpace(baseCurrency))
	if base == "" {
		base = "USD"
	}

	acctByID := make(map[int64]domain.Account, len(accounts))
	for _, a := range accounts {
		acctByID[a.ID] = a
	}

	holdingsByAcct := make(map[int64][]domain.Holding)
	for _, h := range holdings {
		holdingsByAcct[h.AccountID] = append(holdingsByAcct[h.AccountID], h)
	}

	var (
		totalCash     = decimal.Zero
		totalInvested = decimal.Zero
		totalDayChg   = decimal.Zero
		lastFetch     *time.Time
	)

	for _, q := range quotes {
		if !q.FetchedAt.IsZero() {
			t := q.FetchedAt
			if lastFetch == nil || t.After(*lastFetch) {
				lastFetch = &t
			}
		}
	}

	acctVals := make([]domain.AccountValuation, 0, len(accounts))
	for _, a := range accounts {
		fxAcct, _ := market.ResolveFXRate(a.Currency, base, quotes)
		cashBase := a.CashBalance.Mul(fxAcct)

		invBase := decimal.Zero
		acctDayChg := decimal.Zero
		for _, h := range holdingsByAcct[a.ID] {
			valBase, dayChgBase := valueHoldingLot(h, base, quotes)
			invBase = invBase.Add(valBase)
			acctDayChg = acctDayChg.Add(dayChgBase)
		}

		totBase := cashBase.Add(invBase)
		totalCash = totalCash.Add(cashBase)
		totalInvested = totalInvested.Add(invBase)
		totalDayChg = totalDayChg.Add(acctDayChg)

		acctVals = append(acctVals, domain.AccountValuation{
			Account:      a,
			CashBase:     cashBase,
			InvestedBase: invBase,
			TotalBase:    totBase,
			DayChange:    acctDayChg,
		})
	}

	totalNetWorth := totalCash.Add(totalInvested)
	for i := range acctVals {
		if totalNetWorth.IsPositive() {
			acctVals[i].WeightPct = acctVals[i].TotalBase.Mul(hundred).Div(totalNetWorth)
		}
	}

	// Determine scoped totals & filter metadata.
	filterName := "All Accounts"
	scopedCash := totalCash
	scopedInvested := totalInvested
	scopedDayChg := totalDayChg
	if filterAccountID > 0 {
		for _, av := range acctVals {
			if av.Account.ID == filterAccountID {
				filterName = av.Account.Name
				scopedCash = av.CashBase
				scopedInvested = av.InvestedBase
				scopedDayChg = av.DayChange
				break
			}
		}
	}
	scopedTotal := scopedCash.Add(scopedInvested)

	// Build holding rows (aggregated across brokers when filterAccountID == 0, or per-account when filtered).
	rows, totalUnrealPL, totalCostBase, allCostsKnown := buildHoldingRows(
		base, filterAccountID, scopedTotal, scopedInvested, acctByID, holdings, quotes,
	)

	var cashPct, investedPct decimal.Decimal
	if scopedTotal.IsPositive() {
		cashPct = scopedCash.Mul(hundred).Div(scopedTotal)
		investedPct = scopedInvested.Mul(hundred).Div(scopedTotal)
	}

	prevNetWorth := scopedTotal.Sub(scopedDayChg)
	var dayChgPct decimal.Decimal
	if prevNetWorth.IsPositive() {
		dayChgPct = scopedDayChg.Mul(hundred).Div(prevNetWorth)
	}

	var unrealPtr, unrealPctPtr *decimal.Decimal
	if allCostsKnown && len(rows) > 0 {
		plCopy := totalUnrealPL
		unrealPtr = &plCopy
		if totalCostBase.IsPositive() {
			pct := totalUnrealPL.Mul(hundred).Div(totalCostBase)
			unrealPctPtr = &pct
		}
	}

	return domain.PortfolioSummary{
		BaseCurrency:     base,
		FilterAccountID:  filterAccountID,
		FilterName:       filterName,
		TotalNetWorth:    totalNetWorth,
		TotalCash:        totalCash,
		TotalInvested:    totalInvested,
		CashPct:          cashPct,
		InvestedPct:      investedPct,
		DayChangeBase:    scopedDayChg,
		DayChangePct:     dayChgPct,
		TotalUnrealPL:    unrealPtr,
		TotalUnrealPLPct: unrealPctPtr,
		Accounts:         acctVals,
		Holdings:         rows,
		ScopedCashBase:   scopedCash,
		ScopedTotalBase:  scopedTotal,
		LastQuoteTime:    lastFetch,
	}
}

func valueHoldingLot(h domain.Holding, base string, quotes map[string]domain.Quote) (valBase, dayChgBase decimal.Decimal) {
	sym := strings.ToUpper(strings.TrimSpace(h.Symbol))
	q, ok := quotes[sym]
	if !ok || !q.Price.IsPositive() {
		if h.AvgCost != nil && h.AvgCost.IsPositive() {
			// Fallback to cost basis if quote has never been fetched yet.
			fx, _ := market.ResolveFXRate("USD", base, quotes)
			return h.Shares.Mul(*h.AvgCost).Mul(fx), decimal.Zero
		}
		return decimal.Zero, decimal.Zero
	}
	qCcy := q.Currency
	if qCcy == "" {
		qCcy = "USD"
	}
	fx, _ := market.ResolveFXRate(qCcy, base, quotes)
	valBase = h.Shares.Mul(q.Price).Mul(fx)
	prev := q.PrevClose
	if !prev.IsPositive() {
		prev = q.Price
	}
	dayChgBase = h.Shares.Mul(q.Price.Sub(prev)).Mul(fx)
	return valBase, dayChgBase
}

func buildHoldingRows(
	base string,
	filterAccountID int64,
	scopedTotal decimal.Decimal,
	scopedInvested decimal.Decimal,
	acctByID map[int64]domain.Account,
	holdings []domain.Holding,
	quotes map[string]domain.Quote,
) ([]domain.HoldingRow, decimal.Decimal, decimal.Decimal, bool) {
	type aggGroup struct {
		symbol   string
		lots     []domain.Holding
		acctSeen map[int64]string
	}

	groups := make(map[string]*aggGroup)
	var order []string

	for _, h := range holdings {
		if filterAccountID > 0 && h.AccountID != filterAccountID {
			continue
		}
		sym := strings.ToUpper(strings.TrimSpace(h.Symbol))
		g, ok := groups[sym]
		if !ok {
			g = &aggGroup{
				symbol:   sym,
				acctSeen: make(map[int64]string),
			}
			groups[sym] = g
			order = append(order, sym)
		}
		g.lots = append(g.lots, h)
		if a, exists := acctByID[h.AccountID]; exists {
			g.acctSeen[h.AccountID] = a.Name
		}
	}

	rows := make([]domain.HoldingRow, 0, len(order))
	totalUnrealPL := decimal.Zero
	totalCostBase := decimal.Zero
	anyCostPresent := false
	allCostsPresent := true

	for _, sym := range order {
		g := groups[sym]
		q, hasQuote := quotes[sym]
		qCcy := q.Currency
		if qCcy == "" {
			qCcy = "USD"
		}
		fx, _ := market.ResolveFXRate(qCcy, base, quotes)

		totalShares := decimal.Zero
		costSumQuote := decimal.Zero
		lotsWithCost := 0
		for _, lot := range g.lots {
			totalShares = totalShares.Add(lot.Shares)
			if lot.AvgCost != nil {
				costSumQuote = costSumQuote.Add(lot.Shares.Mul(*lot.AvgCost))
				lotsWithCost++
			}
		}

		var avgCostPtr *decimal.Decimal
		partialCost := false
		if lotsWithCost == len(g.lots) && totalShares.IsPositive() {
			avg := costSumQuote.Div(totalShares)
			avgCostPtr = &avg
			anyCostPresent = true
		} else {
			allCostsPresent = false
			if lotsWithCost > 0 {
				partialCost = true
			}
		}

		var latestPrice, valBase, dayChgBase, dayChgPct decimal.Decimal
		if hasQuote && q.Price.IsPositive() {
			latestPrice = q.Price
			valBase = totalShares.Mul(q.Price).Mul(fx)
			prev := q.PrevClose
			if !prev.IsPositive() {
				prev = q.Price
			}
			dayChgBase = totalShares.Mul(q.Price.Sub(prev)).Mul(fx)
			if prev.IsPositive() {
				dayChgPct = q.Price.Sub(prev).Mul(hundred).Div(prev)
			}
		} else if avgCostPtr != nil {
			latestPrice = *avgCostPtr
			valBase = totalShares.Mul(*avgCostPtr).Mul(fx)
		}

		var wNetWorth, wInvested decimal.Decimal
		if scopedTotal.IsPositive() {
			wNetWorth = valBase.Mul(hundred).Div(scopedTotal)
		}
		if scopedInvested.IsPositive() {
			wInvested = valBase.Mul(hundred).Div(scopedInvested)
		}

		var unrealPLPtr, unrealPctPtr *decimal.Decimal
		if avgCostPtr != nil && latestPrice.IsPositive() {
			costBase := costSumQuote.Mul(fx)
			plBase := valBase.Sub(costBase)
			unrealPLPtr = &plBase
			totalUnrealPL = totalUnrealPL.Add(plBase)
			totalCostBase = totalCostBase.Add(costBase)
			if avgCostPtr.IsPositive() {
				pct := latestPrice.Sub(*avgCostPtr).Mul(hundred).Div(*avgCostPtr)
				unrealPctPtr = &pct
			}
		}

		var holdingID, accountID int64
		var acctLabel string
		if len(g.lots) == 1 {
			holdingID = g.lots[0].ID
			accountID = g.lots[0].AccountID
			acctLabel = g.acctSeen[accountID]
		} else {
			acctLabel = fmt.Sprintf("%d brokers", len(g.acctSeen))
		}

		rows = append(rows, domain.HoldingRow{
			HoldingID:       holdingID,
			AccountID:       accountID,
			AccountName:     acctLabel,
			LotCount:        len(g.lots),
			Symbol:          sym,
			Name:            q.Name,
			QuoteCurrency:   qCcy,
			Shares:          totalShares,
			AvgCost:         avgCostPtr,
			PartialCostInfo: partialCost,
			LatestPrice:     latestPrice,
			HasQuote:        hasQuote && q.Price.IsPositive(),
			ValueBase:       valBase,
			DayChangeBase:   dayChgBase,
			DayChangePct:    dayChgPct,
			WeightNetWorth:  wNetWorth,
			WeightInvested:  wInvested,
			UnrealizedPL:    unrealPLPtr,
			UnrealizedPLPct: unrealPctPtr,
		})
	}

	sort.Slice(rows, func(i, j int) bool {
		if !rows[i].ValueBase.Equal(rows[j].ValueBase) {
			return rows[i].ValueBase.GreaterThan(rows[j].ValueBase)
		}
		return rows[i].Symbol < rows[j].Symbol
	})

	return rows, totalUnrealPL, totalCostBase, anyCostPresent && allCostsPresent
}

// BuildSnapshot packages today's global summary and per-account breakdown into a NetWorthSnapshot.
func BuildSnapshot(dateStr string, summary domain.PortfolioSummary) domain.NetWorthSnapshot {
	p := snapshotPayload{
		Accounts: make(map[string]string, len(summary.Accounts)),
	}
	for _, av := range summary.Accounts {
		p.Accounts[strconv.FormatInt(av.Account.ID, 10)] = av.TotalBase.StringFixed(4)
	}
	raw, _ := json.Marshal(p)
	return domain.NetWorthSnapshot{
		Date:          dateStr,
		BaseCurrency:  summary.BaseCurrency,
		TotalNetWorth: summary.TotalNetWorth,
		TotalCash:     summary.TotalCash,
		TotalInvested: summary.TotalInvested,
		PayloadJSON:   string(raw),
	}
}

// BuildHistorySeries constructs the hybrid historical Net Worth line chart series:
// - Uses recorded SQLite snapshots on or after the earliest snapshot date.
// - Backfills earlier dates using current scoped cash + current scoped holdings * historical daily closes.
func BuildHistorySeries(
	now time.Time,
	tr domain.TimeRange,
	filterAccountID int64,
	summary domain.PortfolioSummary,
	accounts []domain.Account,
	holdings []domain.Holding,
	quotes map[string]domain.Quote,
	historyMap map[string]map[string]decimal.Decimal,
	snapshots []domain.NetWorthSnapshot,
) domain.HistorySeries {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	todayStr := today.Format("2006-01-02")

	var start time.Time
	switch tr {
	case domain.Range1W:
		start = today.AddDate(0, 0, -7)
	case domain.Range1M:
		start = today.AddDate(0, -1, 0)
	case domain.Range1Y:
		start = today.AddDate(-1, 0, 0)
	case domain.RangeAll:
		start = today.AddDate(-1, 0, 0)
		if len(snapshots) > 0 {
			if t, err := time.Parse("2006-01-02", snapshots[0].Date); err == nil && t.Before(start) {
				start = t
			}
		}
		for _, symHist := range historyMap {
			for dStr := range symHist {
				if t, err := time.Parse("2006-01-02", dStr); err == nil && t.Before(start) {
					start = t
				}
			}
		}
	default:
		start = today.AddDate(0, 0, -7)
	}

	// Index snapshots by date.
	type parsedSnap struct {
		total   decimal.Decimal
		perAcct map[int64]decimal.Decimal
	}
	snapByDate := make(map[string]parsedSnap, len(snapshots))
	firstSnapDate := ""
	for _, s := range snapshots {
		if firstSnapDate == "" || s.Date < firstSnapDate {
			firstSnapDate = s.Date
		}
		ps := parsedSnap{
			total:   s.TotalNetWorth,
			perAcct: make(map[int64]decimal.Decimal),
		}
		if s.PayloadJSON != "" {
			var pl snapshotPayload
			if err := json.Unmarshal([]byte(s.PayloadJSON), &pl); err == nil {
				for k, v := range pl.Accounts {
					id, err1 := strconv.ParseInt(k, 10, 64)
					val, err2 := decimal.NewFromString(v)
					if err1 == nil && err2 == nil {
						ps.perAcct[id] = val
					}
				}
			}
		}
		snapByDate[s.Date] = ps
	}

	// Pre-sort historical price dates per symbol for fast <= date lookup.
	type datedPrice struct {
		date  string
		price decimal.Decimal
	}
	sortedHist := make(map[string][]datedPrice, len(historyMap))
	for sym, dm := range historyMap {
		list := make([]datedPrice, 0, len(dm))
		for d, p := range dm {
			list = append(list, datedPrice{date: d, price: p})
		}
		sort.Slice(list, func(i, j int) bool { return list[i].date < list[j].date })
		sortedHist[strings.ToUpper(sym)] = list
	}

	lookupHistClose := func(symbol, dateStr string) (decimal.Decimal, bool) {
		list := sortedHist[symbol]
		if len(list) == 0 {
			return decimal.Zero, false
		}
		// Binary search for latest bar <= dateStr.
		idx := sort.Search(len(list), func(i int) bool {
			return list[i].date > dateStr
		})
		if idx > 0 {
			return list[idx-1].price, true
		}
		// Before earliest available bar in window: fall back to earliest known bar.
		return list[0].price, true
	}

	// Filter holdings for backfill calculation.
	var scopedHoldings []domain.Holding
	for _, h := range holdings {
		if filterAccountID > 0 && h.AccountID != filterAccountID {
			continue
		}
		scopedHoldings = append(scopedHoldings, h)
	}

	estimateAtDate := func(dateStr string) decimal.Decimal {
		inv := decimal.Zero
		for _, h := range scopedHoldings {
			sym := strings.ToUpper(strings.TrimSpace(h.Symbol))
			q := quotes[sym]
			qCcy := q.Currency
			if qCcy == "" {
				qCcy = "USD"
			}
			fx, _ := market.ResolveFXRate(qCcy, summary.BaseCurrency, quotes)

			price, ok := lookupHistClose(sym, dateStr)
			if !ok || !price.IsPositive() {
				if q.Price.IsPositive() {
					price = q.Price
				} else if h.AvgCost != nil {
					price = *h.AvgCost
				}
			}
			inv = inv.Add(h.Shares.Mul(price).Mul(fx))
		}
		return summary.ScopedCashBase.Add(inv)
	}

	var points []domain.HistoryPoint
	hasEstimated := false
	var lastCarrySnap *decimal.Decimal

	for d := start; !d.After(today); d = d.AddDate(0, 0, 1) {
		dStr := d.Format("2006-01-02")
		if dStr == todayStr {
			points = append(points, domain.HistoryPoint{
				Date:      d,
				DateStr:   dStr,
				Value:     summary.ScopedTotalBase,
				Estimated: false,
			})
			continue
		}

		if firstSnapDate != "" && dStr >= firstSnapDate {
			if ps, ok := snapByDate[dStr]; ok {
				val := ps.total
				if filterAccountID > 0 {
					if acctVal, exists := ps.perAcct[filterAccountID]; exists {
						val = acctVal
					} else {
						val = estimateAtDate(dStr)
					}
				}
				vCopy := val
				lastCarrySnap = &vCopy
				points = append(points, domain.HistoryPoint{
					Date:      d,
					DateStr:   dStr,
					Value:     val,
					Estimated: false,
				})
				continue
			}
			if lastCarrySnap != nil {
				points = append(points, domain.HistoryPoint{
					Date:      d,
					DateStr:   dStr,
					Value:     *lastCarrySnap,
					Estimated: false,
				})
				continue
			}
		}

		// Prior to first recorded snapshot -> backfill estimate.
		hasEstimated = true
		points = append(points, domain.HistoryPoint{
			Date:      d,
			DateStr:   dStr,
			Value:     estimateAtDate(dStr),
			Estimated: true,
		})
	}

	var startVal, endVal, chgBase, chgPct decimal.Decimal
	if len(points) > 0 {
		startVal = points[0].Value
		endVal = points[len(points)-1].Value
		chgBase = endVal.Sub(startVal)
		if startVal.IsPositive() {
			chgPct = chgBase.Mul(hundred).Div(startVal)
		}
	}

	return domain.HistorySeries{
		Range:             tr,
		Points:            points,
		FirstSnapshotDate: firstSnapDate,
		HasEstimated:      hasEstimated,
		StartValue:        startVal,
		EndValue:          endVal,
		ChangeBase:        chgBase,
		ChangePct:         chgPct,
	}
}
