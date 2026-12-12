package tui

import (
	"fmt"
	"strings"

	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/charmbracelet/lipgloss"
	"github.com/shopspring/decimal"
)

func (m *AppModel) renderBlotterTab(bodyW, bodyH int) string {
	hdr := m.renderBlotterHeaderBar(bodyW)
	hdrH := lipgloss.Height(hdr)
	remH := maxInt(10, bodyH-hdrH)

	ordersH := maxInt(7, remH*58/100)
	ledgerH := maxInt(5, remH-ordersH)

	return lipgloss.JoinVertical(
		lipgloss.Left,
		hdr,
		m.renderOrdersTablePane(bodyW, ordersH),
		m.renderPaperLedgerPane(bodyW, ledgerH),
	)
}

func (m *AppModel) renderBlotterHeaderBar(outerW int) string {
	s := m.styles
	innerW := maxInt(20, outerW-4)

	openCnt, filledCnt := 0, 0
	realizedTotal := decimal.Zero
	for _, ord := range m.paperOrders {
		if ord.Status == domain.OrderOpen {
			openCnt++
		} else if ord.Status == domain.OrderFilled {
			filledCnt++
			realizedTotal = realizedTotal.Add(ord.RealizedPnL)
		}
	}

	realStr := domain.FormatSignedMoney(realizedTotal, m.ws.BaseCurrency, m.privacy)
	realStyle := s.SignedStyle(realizedTotal.IsPositive(), realizedTotal.IsNegative())

	left := fmt.Sprintf("%s   Open: %s  ·  Filled: %s  ·  Realized P&L: %s",
		s.PaneTitleFocus.Render("OMS PAPER EXECUTION DESK"),
		s.Warning.Bold(true).Render(fmt.Sprintf("%d", openCnt)),
		s.Positive.Bold(true).Render(fmt.Sprintf("%d", filledCnt)),
		realStyle.Bold(true).Render(realStr),
	)
	right := s.Muted.Render("[o] +New Order Ticket  •  [F] Fill Open  •  [x] Cancel  •  [V] Post Dividend")
	return renderPaneBox(s.PaneBlurred, outerW, 3, joinLR(left, right, innerW))
}

func (m *AppModel) renderOrdersTablePane(outerW, outerH int) string {
	s := m.styles
	innerW := maxInt(20, outerW-4)
	innerH := maxInt(4, outerH-2)

	topLine := joinLR(
		s.PaneTitleFocus.Render(fmt.Sprintf("Paper Order Blotter (%d tickets)", len(m.paperOrders))),
		s.Muted.Render("Commission: $0.0035/sh ($0.35 min) · 50% short margin"),
		innerW,
	)

	colHdr := renderRowLine(s.TableHeader, strings.Join([]string{
		padRight("  ID", 6),
		padRight("TIME", 12),
		padRight("ACCOUNT", 13),
		padRight("SIDE", 7),
		padRight("SYM", 7),
		padRight("TYPE", 7),
		padLeft("QTY", 9),
		padLeft("LIMIT/FILL", 11),
		padRight("STATUS", 10),
		padLeft("REAL P&L", 11),
		padRight("STRATEGY", maxInt(10, innerW-103)),
	}, " "), innerW)

	bodyRows := maxInt(1, innerH-3)
	if len(m.paperOrders) == 0 {
		empty := "  " + s.Muted.Render("No paper orders submitted yet — press [o] to stage a BUY / SELL / SHORT / COVER ticket.")
		return renderPaneBox(s.PaneFocused, outerW, outerH, topLine+"\n"+colHdr+"\n\n"+empty)
	}

	m.orderCursor = clampInt(m.orderCursor, 0, len(m.paperOrders)-1)
	if m.orderCursor < m.orderScroll {
		m.orderScroll = m.orderCursor
	} else if m.orderCursor >= m.orderScroll+bodyRows {
		m.orderScroll = m.orderCursor - bodyRows + 1
	}
	m.orderScroll = clampInt(m.orderScroll, 0, maxInt(0, len(m.paperOrders)-bodyRows))

	stratW := maxInt(10, innerW-103)
	lines := []string{topLine, colHdr}
	end := minInt(len(m.paperOrders), m.orderScroll+bodyRows)
	for i := m.orderScroll; i < end; i++ {
		ord := m.paperOrders[i]
		sel := i == m.orderCursor
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		pxStr := "MKT"
		if ord.AvgFillPrice != nil && ord.AvgFillPrice.IsPositive() {
			pxStr = "$" + ord.AvgFillPrice.StringFixed(2)
		} else if ord.LimitPrice != nil && ord.LimitPrice.IsPositive() {
			pxStr = "L$" + ord.LimitPrice.StringFixed(2)
		}

		pnlStr := "—"
		if !ord.RealizedPnL.IsZero() {
			pnlStr = domain.FormatSignedMoney(ord.RealizedPnL, m.ws.BaseCurrency, m.privacy)
		}

		sideCell := padRight(string(ord.Side), 7)
		statusCell := padRight(string(ord.Status), 10)
		if !sel {
			if ord.Side == domain.OrderBuy || ord.Side == domain.OrderCover {
				sideCell = s.Positive.Bold(true).Render(sideCell)
			} else {
				sideCell = s.Negative.Bold(true).Render(sideCell)
			}
			switch ord.Status {
			case domain.OrderFilled:
				statusCell = s.Positive.Render(statusCell)
			case domain.OrderOpen:
				statusCell = s.Warning.Bold(true).Render(statusCell)
			case domain.OrderCancelled, domain.OrderRejected:
				statusCell = s.Muted.Render(statusCell)
			}
		}

		row := strings.Join([]string{
			padRight(fmt.Sprintf("%s#%d", prefix, ord.ID), 6),
			padRight(ord.CreatedAt.Local().Format("Jan02 15:04"), 12),
			padRight(truncateWidth(ord.AccountName, 13), 13),
			sideCell,
			padRight(truncateWidth(ord.Symbol, 7), 7),
			padRight(string(ord.OrderType), 7),
			padLeft(domain.FormatShares(ord.Quantity, m.privacy), 9),
			padLeft(truncateWidth(pxStr, 11), 11),
			statusCell,
			padLeft(truncateWidth(pnlStr, 11), 11),
			padRight(truncateWidth(ord.Strategy, stratW), stratW),
		}, " ")

		if sel {
			lines = append(lines, renderRowLine(s.RowCursor, row, innerW))
		} else {
			lines = append(lines, row)
		}
	}

	return renderPaneBox(s.PaneFocused, outerW, outerH, strings.Join(lines, "\n"))
}

func (m *AppModel) renderPaperLedgerPane(outerW, outerH int) string {
	s := m.styles
	innerW := maxInt(20, outerW-4)
	innerH := maxInt(4, outerH-2)

	topLine := joinLR(
		s.PaneTitleBlur.Render(fmt.Sprintf("Immutable Cash & Dividend Ledger (%d entries)", len(m.paperLedger))),
		s.Muted.Render("Press [V] to post cash dividend per share"),
		innerW,
	)

	colHdr := renderRowLine(s.TableHeader, strings.Join([]string{
		padRight("  TIME", 14),
		padRight("ACCOUNT", 15),
		padRight("TYPE", 11),
		padRight("SYM", 7),
		padLeft("AMOUNT", 13),
		padRight("DESCRIPTION", maxInt(16, innerW-66)),
	}, " "), innerW)

	bodyRows := maxInt(1, innerH-3)
	if len(m.paperLedger) == 0 {
		return renderPaneBox(s.PaneBlurred, outerW, outerH, topLine+"\n"+colHdr+"\n  "+s.Muted.Render("No non-order ledger movements yet (dividends, fees, adjustments appear here)."))
	}

	descW := maxInt(16, innerW-66)
	lines := []string{topLine, colHdr}
	for i := 0; i < minInt(bodyRows, len(m.paperLedger)); i++ {
		e := m.paperLedger[i]
		amtStr := domain.FormatSignedMoney(e.Amount, m.ws.BaseCurrency, m.privacy)
		amtCell := s.SignedStyle(e.Amount.IsPositive(), e.Amount.IsNegative()).Render(padLeft(truncateWidth(amtStr, 13), 13))
		lines = append(lines, strings.Join([]string{
			padRight("  "+e.CreatedAt.Local().Format("Jan02 15:04"), 14),
			padRight(truncateWidth(e.AccountName, 15), 15),
			padRight(truncateWidth(e.EntryType, 11), 11),
			padRight(truncateWidth(e.Symbol, 7), 7),
			amtCell,
			padRight(truncateWidth(e.Description, descW), descW),
		}, " "))
	}

	return renderPaneBox(s.PaneBlurred, outerW, outerH, strings.Join(lines, "\n"))
}
