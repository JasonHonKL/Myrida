package server

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/JasonHonKL/Myrida/internal/api"
	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/shopspring/decimal"
)

var (
	paperCommissionPerShare = decimal.NewFromFloat(0.0035)
	paperCommissionMinimum  = decimal.NewFromFloat(0.35)
	paperInitialMargin      = decimal.NewFromFloat(0.5)
)

func (s *Server) handleListOrders(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if value, err := strconv.Atoi(raw); err == nil {
			limit = value
		}
	}
	orders, err := s.store.ListPaperOrders(limit, r.URL.Query().Get("status"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if orders == nil {
		orders = []domain.PaperOrder{}
	}
	strategy := strings.TrimSpace(r.URL.Query().Get("strategy"))
	filtered := orders[:0]
	for i := range orders {
		if strategy != "" && !strings.EqualFold(orders[i].Strategy, strategy) {
			continue
		}
		events, err := s.store.ListPaperOrderEvents(orders[i].ID)
		if err == nil {
			orders[i].Events = events
		}
		filtered = append(filtered, orders[i])
	}
	writeJSON(w, http.StatusOK, filtered)
}

func (s *Server) handleCreateOrder(w http.ResponseWriter, r *http.Request) {
	var req api.CreatePaperOrderRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid order ticket: %w", err))
		return
	}
	symbol := strings.ToUpper(strings.TrimSpace(req.Symbol))
	if req.AccountID <= 0 {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("account is required"))
		return
	}
	if symbol == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("symbol is required"))
		return
	}
	if len(symbol) > 20 {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("symbol is too long"))
		return
	}
	if !req.Quantity.IsPositive() {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("quantity must be greater than zero"))
		return
	}
	if req.Quantity.GreaterThan(decimal.NewFromInt(1_000_000)) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("quantity exceeds the paper ticket limit"))
		return
	}
	switch req.Side {
	case domain.OrderBuy, domain.OrderSell, domain.OrderShort, domain.OrderCover:
	default:
		writeErr(w, http.StatusBadRequest, fmt.Errorf("side must be BUY, SELL, SHORT or COVER"))
		return
	}
	if req.OrderType != domain.OrderMarket && req.OrderType != domain.OrderLimit {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("order type must be MARKET or LIMIT"))
		return
	}
	if req.OrderType == domain.OrderLimit && (req.LimitPrice == nil || !req.LimitPrice.IsPositive()) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("limit price must be greater than zero for LIMIT orders"))
		return
	}
	req.Strategy = strings.TrimSpace(req.Strategy)
	if req.Strategy == "" {
		req.Strategy = "Manual"
	}
	if len(req.Strategy) > 40 {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("strategy tag is limited to 40 characters"))
		return
	}
	req.Notes = strings.TrimSpace(req.Notes)
	if len(req.Notes) > 500 {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("notes are limited to 500 characters"))
		return
	}
	account, err := s.store.GetAccount(req.AccountID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("account not found"))
		return
	}
	quotes, _ := s.store.GetQuotesMap()
	quote, quoteOK := quotes[symbol]
	if !quoteOK || !quote.Price.IsPositive() {
		writeErr(w, http.StatusUnprocessableEntity, fmt.Errorf("no live quote for %s; refresh the market tape first", symbol))
		return
	}

	s.orderMu.Lock()
	defer s.orderMu.Unlock()
	order := domain.PaperOrder{
		AccountID:   account.ID,
		AccountName: account.Name,
		Symbol:      symbol,
		Side:        req.Side,
		OrderType:   req.OrderType,
		Quantity:    req.Quantity,
		LimitPrice:  req.LimitPrice,
		Status:      domain.OrderOpen,
		FilledQty:   decimal.Zero,
		Strategy:    req.Strategy,
		Fees:        decimal.Zero,
		RealizedPnL: decimal.Zero,
		Notes:       req.Notes,
	}
	order.Fees = paperCommission(req.Quantity)
	order, err = s.store.CreatePaperOrder(order)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.addOrderEvent(order.ID, "CREATED", fmt.Sprintf("Ticket accepted · strategy %s · fee %s", order.Strategy, order.Fees.StringFixed(2)), nil, &order.Quantity)

	validated, fillErr := s.validateOrderLocked(order, account, quote)
	if fillErr != nil {
		s.rejectOrderLocked(order, fillErr.Error(), quote.Price)
		s.writeOrder(w, order.ID, http.StatusCreated)
		return
	}
	if !orderMarketable(order, quote.Price) {
		limit := ""
		if order.LimitPrice != nil {
			limit = order.LimitPrice.StringFixed(2)
		}
		s.addOrderEvent(order.ID, "WORKING", fmt.Sprintf("Limit order working · %s %s @ %s", order.Side, order.Quantity.String(), limit), nil, &order.Quantity)
		s.writeOrder(w, order.ID, http.StatusCreated)
		return
	}
	if _, err := s.executeFillLocked(validated, quote, "Filled at market"); err != nil {
		s.rejectOrderLocked(order, err.Error(), quote.Price)
		s.writeOrder(w, order.ID, http.StatusCreated)
		return
	}
	s.writeOrder(w, order.ID, http.StatusCreated)
}

func (s *Server) handleCancelOrder(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid order id"))
		return
	}
	s.orderMu.Lock()
	defer s.orderMu.Unlock()
	order, err := s.store.GetPaperOrder(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, fmt.Errorf("order not found"))
		return
	}
	if order.Status != domain.OrderOpen {
		writeErr(w, http.StatusConflict, fmt.Errorf("only OPEN orders can be cancelled"))
		return
	}
	if err := s.store.UpdatePaperOrderExecution(order.ID, domain.OrderCancelled, order.FilledQty, order.AvgFillPrice); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.addOrderEvent(order.ID, "CANCELLED", "Cancelled by desk", nil, nil)
	s.writeOrder(w, order.ID, http.StatusOK)
}

func (s *Server) handleFillOrder(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid order id"))
		return
	}
	s.orderMu.Lock()
	defer s.orderMu.Unlock()
	order, err := s.store.GetPaperOrder(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, fmt.Errorf("order not found"))
		return
	}
	if order.Status != domain.OrderOpen {
		writeErr(w, http.StatusConflict, fmt.Errorf("only OPEN orders can be filled"))
		return
	}
	quotes, _ := s.store.GetQuotesMap()
	quote, ok := quotes[order.Symbol]
	if !ok || !quote.Price.IsPositive() {
		writeErr(w, http.StatusUnprocessableEntity, fmt.Errorf("no live quote for %s", order.Symbol))
		return
	}
	if !orderMarketable(order, quote.Price) {
		writeErr(w, http.StatusConflict, fmt.Errorf("limit is not marketable against the current quote"))
		return
	}
	account, err := s.store.GetAccount(order.AccountID)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err)
		return
	}
	if _, err := s.validateOrderLocked(order, account, quote); err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err)
		return
	}
	if _, err := s.executeFillLocked(order, quote, "Filled manually from the paper blotter"); err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err)
		return
	}
	s.writeOrder(w, order.ID, http.StatusOK)
}

func (s *Server) handleExportOrdersCSV(w http.ResponseWriter, r *http.Request) {
	orders, err := s.store.ListPaperOrders(1000, "")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	ledger, _ := s.store.ListPaperLedgerEntries(1000)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="myrida-orders-%s.csv"`, time.Now().Format("20060102")))
	w.Header().Set("Cache-Control", "no-store")
	writer := csv.NewWriter(w)
	write := func(row ...string) { _ = writer.Write(row) }
	write("Myrida Paper Order Blotter")
	write("Generated", time.Now().UTC().Format(time.RFC3339))
	write()
	write("Orders")
	write("ID", "Created", "Updated", "Account", "Symbol", "Side", "Type", "Quantity", "Limit", "Status", "Filled Qty", "Avg Fill", "Strategy", "Fees", "Realized PnL", "Notes")
	for _, order := range orders {
		limit := ""
		if order.LimitPrice != nil {
			limit = order.LimitPrice.String()
		}
		avg := ""
		if order.AvgFillPrice != nil {
			avg = order.AvgFillPrice.String()
		}
		write(
			strconv.FormatInt(order.ID, 10), order.CreatedAt.Format(time.RFC3339), order.UpdatedAt.Format(time.RFC3339),
			order.AccountName, order.Symbol, string(order.Side), string(order.OrderType), order.Quantity.String(), limit,
			string(order.Status), order.FilledQty.String(), avg, order.Strategy, order.Fees.String(), order.RealizedPnL.String(), order.Notes,
		)
	}
	write()
	write("Strategy Attribution")
	write("Strategy", "Orders", "Filled", "Realized PnL", "Fees", "Gross Realized")
	for _, row := range summarizeOrdersByStrategy(orders) {
		write(row.Strategy, strconv.Itoa(row.Orders), strconv.Itoa(row.Filled), row.RealizedPnL.String(), row.Fees.String(), row.GrossRealized.String())
	}
	write()
	write("Audit Trail")
	write("Order ID", "Created", "Event", "Message", "Price", "Quantity")
	for _, order := range orders {
		events, _ := s.store.ListPaperOrderEvents(order.ID)
		for _, event := range events {
			price := ""
			if event.Price != nil {
				price = event.Price.String()
			}
			qty := ""
			if event.Quantity != nil {
				qty = event.Quantity.String()
			}
			write(strconv.FormatInt(order.ID, 10), event.CreatedAt.Format(time.RFC3339), event.EventType, event.Message, price, qty)
		}
	}
	if len(ledger) > 0 {
		write()
		write("Corporate Actions")
		write("ID", "Created", "Account", "Symbol", "Type", "Amount", "Description")
		for _, entry := range ledger {
			write(strconv.FormatInt(entry.ID, 10), entry.CreatedAt.Format(time.RFC3339), entry.AccountName, entry.Symbol, entry.EntryType, entry.Amount.String(), entry.Description)
		}
	}
	writer.Flush()
}

func (s *Server) validateOrderLocked(order domain.PaperOrder, account domain.Account, quote domain.Quote) (domain.PaperOrder, error) {
	quoteCurrency := strings.ToUpper(strings.TrimSpace(quote.Currency))
	if quoteCurrency == "" {
		quoteCurrency = account.Currency
	}
	if !strings.EqualFold(account.Currency, quoteCurrency) {
		return order, fmt.Errorf("account is %s but the quote is %s; paper FX is not modelled", account.Currency, quoteCurrency)
	}
	if order.Side == domain.OrderBuy || order.Side == domain.OrderShort || order.Side == domain.OrderCover {
		if account.Type != domain.AccountBroker {
			return order, fmt.Errorf("%s orders require a BROKER account", order.Side)
		}
	}
	holding, holdingErr := s.store.GetHoldingByAccountSymbol(account.ID, order.Symbol)
	shares := decimal.Zero
	avgCost := decimal.Zero
	if holdingErr == nil {
		shares = holding.Shares
		if holding.AvgCost != nil {
			avgCost = *holding.AvgCost
		}
	}
	notional := quote.Price.Mul(order.Quantity)
	fees := paperCommission(order.Quantity)
	switch order.Side {
	case domain.OrderBuy:
		if shares.IsNegative() {
			return order, fmt.Errorf("position is short %s; use COVER before buying", order.Symbol)
		}
		if account.CashBalance.LessThan(notional.Add(fees)) {
			return order, fmt.Errorf("insufficient cash: need %s, available %s", notional.Add(fees).StringFixed(2), account.CashBalance.StringFixed(2))
		}
	case domain.OrderSell:
		if !shares.IsPositive() {
			return order, fmt.Errorf("no long %s position; use SHORT to open a short", order.Symbol)
		}
		if shares.LessThan(order.Quantity) {
			return order, fmt.Errorf("insufficient shares: need %s, available %s", order.Quantity.String(), shares.String())
		}
	case domain.OrderShort:
		if shares.IsPositive() {
			return order, fmt.Errorf("long %s position exists; close it before opening a short", order.Symbol)
		}
		existingShort := decimal.Zero
		if shares.IsNegative() {
			existingShort = shares.Abs()
		}
		requiredMargin := quote.Price.Mul(existingShort.Add(order.Quantity)).Mul(paperInitialMargin).Add(fees)
		if account.CashBalance.LessThan(requiredMargin) {
			return order, fmt.Errorf("insufficient margin: need %s at 50%% initial margin, available %s", requiredMargin.StringFixed(2), account.CashBalance.StringFixed(2))
		}
	case domain.OrderCover:
		if !shares.IsNegative() {
			return order, fmt.Errorf("no short %s position to cover", order.Symbol)
		}
		if shares.Abs().LessThan(order.Quantity) {
			return order, fmt.Errorf("cover exceeds short: need %s, short %s", order.Quantity.String(), shares.Abs().String())
		}
		if account.CashBalance.LessThan(notional.Add(fees)) {
			return order, fmt.Errorf("insufficient cash to cover: need %s, available %s", notional.Add(fees).StringFixed(2), account.CashBalance.StringFixed(2))
		}
	}
	_ = avgCost
	if !orderMarketable(order, quote.Price) {
		return order, nil
	}
	return order, nil
}

func (s *Server) executeFillLocked(order domain.PaperOrder, quote domain.Quote, message string) (domain.PaperOrder, error) {
	if !orderMarketable(order, quote.Price) {
		return order, fmt.Errorf("limit is not marketable")
	}
	account, err := s.store.GetAccount(order.AccountID)
	if err != nil {
		return order, err
	}
	if account.Type != domain.AccountBroker && order.Side != domain.OrderSell {
		return order, fmt.Errorf("%s orders require a BROKER account", order.Side)
	}
	price := quote.Price
	qty := order.Quantity
	fees := paperCommission(qty)
	notional := price.Mul(qty)
	holding, holdingErr := s.store.GetHoldingByAccountSymbol(account.ID, order.Symbol)
	realized := decimal.Zero
	switch order.Side {
	case domain.OrderBuy:
		if holdingErr == nil && holding.Shares.IsNegative() {
			return order, fmt.Errorf("position is short; cover it before buying")
		}
		if account.CashBalance.LessThan(notional.Add(fees)) {
			return order, fmt.Errorf("insufficient cash")
		}
		if err := s.store.UpdateAccount(account.ID, account.Name, account.Currency, account.CashBalance.Sub(notional).Sub(fees)); err != nil {
			return order, err
		}
		position := qty
		avg := price
		if holdingErr == nil {
			position = holding.Shares.Add(qty)
			if holding.AvgCost != nil && position.IsPositive() {
				total := holding.Shares.Mul(*holding.AvgCost).Add(qty.Mul(price))
				avg = total.Div(position)
			}
		}
		if _, err := s.store.SetHoldingPosition(account.ID, order.Symbol, position, &avg); err != nil {
			return order, err
		}
		realized = fees.Neg()
	case domain.OrderSell:
		if holdingErr != nil || !holding.Shares.IsPositive() {
			return order, fmt.Errorf("no long position to sell")
		}
		if holding.Shares.LessThan(qty) {
			return order, fmt.Errorf("insufficient shares")
		}
		if holding.AvgCost != nil {
			realized = price.Sub(*holding.AvgCost).Mul(qty).Sub(fees)
		} else {
			realized = fees.Neg()
		}
		remaining := holding.Shares.Sub(qty)
		if err := s.store.UpdateAccount(account.ID, account.Name, account.Currency, account.CashBalance.Add(notional).Sub(fees)); err != nil {
			return order, err
		}
		if _, err := s.store.SetHoldingPosition(account.ID, order.Symbol, remaining, holding.AvgCost); err != nil {
			return order, err
		}
	case domain.OrderShort:
		if holdingErr == nil && holding.Shares.IsPositive() {
			return order, fmt.Errorf("close the long position before shorting")
		}
		existingShort := decimal.Zero
		avg := price
		if holdingErr == nil && holding.Shares.IsNegative() {
			existingShort = holding.Shares.Abs()
			if holding.AvgCost != nil {
				total := existingShort.Mul(*holding.AvgCost).Add(qty.Mul(price))
				avg = total.Div(existingShort.Add(qty))
			}
		}
		position := existingShort.Add(qty).Neg()
		if err := s.store.UpdateAccount(account.ID, account.Name, account.Currency, account.CashBalance.Add(notional).Sub(fees)); err != nil {
			return order, err
		}
		if _, err := s.store.SetHoldingPosition(account.ID, order.Symbol, position, &avg); err != nil {
			return order, err
		}
		realized = fees.Neg()
	case domain.OrderCover:
		if holdingErr != nil || !holding.Shares.IsNegative() {
			return order, fmt.Errorf("no short position to cover")
		}
		if holding.Shares.Abs().LessThan(qty) {
			return order, fmt.Errorf("cover exceeds short")
		}
		if account.CashBalance.LessThan(notional.Add(fees)) {
			return order, fmt.Errorf("insufficient cash to cover")
		}
		if holding.AvgCost != nil {
			realized = holding.AvgCost.Sub(price).Mul(qty).Sub(fees)
		} else {
			realized = fees.Neg()
		}
		remaining := holding.Shares.Add(qty)
		if err := s.store.UpdateAccount(account.ID, account.Name, account.Currency, account.CashBalance.Sub(notional).Sub(fees)); err != nil {
			return order, err
		}
		if _, err := s.store.SetHoldingPosition(account.ID, order.Symbol, remaining, holding.AvgCost); err != nil {
			return order, err
		}
	default:
		return order, fmt.Errorf("unsupported side %s", order.Side)
	}
	if err := s.store.UpdatePaperOrderFill(order.ID, domain.OrderFilled, qty, &price, fees, realized); err != nil {
		return order, err
	}
	s.addOrderEvent(order.ID, "FILLED", fmt.Sprintf("%s · %s @ %s · fee %s · realized %s", message, qty.String(), price.StringFixed(2), fees.StringFixed(2), realized.StringFixed(2)), &price, &qty)
	s.recordTodaySnapshot()
	return s.store.LoadPaperOrderWithEvents(order.ID)
}

func (s *Server) rejectOrderLocked(order domain.PaperOrder, reason string, price decimal.Decimal) {
	_ = s.store.UpdatePaperOrderExecution(order.ID, domain.OrderRejected, decimal.Zero, nil)
	s.addOrderEvent(order.ID, "REJECTED", reason, &price, &order.Quantity)
}

func (s *Server) addOrderEvent(orderID int64, eventType, message string, price, quantity *decimal.Decimal) {
	_, _ = s.store.AddPaperOrderEvent(domain.PaperOrderEvent{
		OrderID:   orderID,
		EventType: eventType,
		Message:   message,
		Price:     price,
		Quantity:  quantity,
	})
}

func (s *Server) writeOrder(w http.ResponseWriter, id int64, status int) {
	order, err := s.store.LoadPaperOrderWithEvents(id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, status, order)
}

func orderMarketable(order domain.PaperOrder, price decimal.Decimal) bool {
	if order.OrderType == domain.OrderMarket {
		return true
	}
	if order.LimitPrice == nil {
		return false
	}
	if order.Side == domain.OrderBuy || order.Side == domain.OrderCover {
		return price.LessThanOrEqual(*order.LimitPrice)
	}
	return price.GreaterThanOrEqual(*order.LimitPrice)
}

func paperCommission(qty decimal.Decimal) decimal.Decimal {
	fee := qty.Abs().Mul(paperCommissionPerShare)
	if fee.LessThan(paperCommissionMinimum) {
		fee = paperCommissionMinimum
	}
	return fee.Round(2)
}

type strategySummary struct {
	Strategy      string
	Orders        int
	Filled        int
	RealizedPnL   decimal.Decimal
	Fees          decimal.Decimal
	GrossRealized decimal.Decimal
}

func summarizeOrdersByStrategy(orders []domain.PaperOrder) []strategySummary {
	index := map[string]int{}
	out := make([]strategySummary, 0)
	for _, order := range orders {
		if _, ok := index[order.Strategy]; !ok {
			index[order.Strategy] = len(out)
			out = append(out, strategySummary{Strategy: order.Strategy})
		}
		row := &out[index[order.Strategy]]
		row.Orders++
		if order.Status == domain.OrderFilled {
			row.Filled++
			row.RealizedPnL = row.RealizedPnL.Add(order.RealizedPnL)
			row.Fees = row.Fees.Add(order.Fees)
			row.GrossRealized = row.GrossRealized.Add(order.RealizedPnL.Add(order.Fees))
		}
	}
	return out
}

// fillWorkingOrders is called after quote sync so working LIMIT tickets that
// become marketable transition to FILLED without a user action.
func (s *Server) fillWorkingOrders() {
	if s == nil || s.store == nil {
		return
	}
	s.orderMu.Lock()
	defer s.orderMu.Unlock()
	orders, err := s.store.ListPaperOrders(500, string(domain.OrderOpen))
	if err != nil || len(orders) == 0 {
		return
	}
	quotes, _ := s.store.GetQuotesMap()
	for _, order := range orders {
		quote, ok := quotes[order.Symbol]
		if !ok || !quote.Price.IsPositive() || !orderMarketable(order, quote.Price) {
			continue
		}
		account, err := s.store.GetAccount(order.AccountID)
		if err != nil {
			continue
		}
		if _, err := s.validateOrderLocked(order, account, quote); err != nil {
			continue
		}
		_, _ = s.executeFillLocked(order, quote, "Auto-filled on quote update")
	}
}
