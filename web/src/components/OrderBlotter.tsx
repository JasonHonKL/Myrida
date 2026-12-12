import { useCallback, useEffect, useMemo, useState } from 'react'
import * as api from '../api'
import { Icon } from './Icons'
import { Badge, EmptyState, Segmented } from './ui'
import { money, num, relativeTime, shares } from '../format'
import { useTerminal } from '../store'
import type { OrderSide, OrderStatus, OrderType, PaperLedgerEntry, PaperOrder } from '../types'

const STATUS_FILTERS: { value: 'ALL' | OrderStatus; label: string }[] = [
  { value: 'ALL', label: 'All' },
  { value: 'OPEN', label: 'Working' },
  { value: 'FILLED', label: 'Filled' },
  { value: 'CANCELLED', label: 'Cancelled' },
  { value: 'REJECTED', label: 'Rejected' },
]

const SIDES: { value: OrderSide; label: string }[] = [
  { value: 'BUY', label: 'Buy' },
  { value: 'SELL', label: 'Sell' },
  { value: 'SHORT', label: 'Short' },
  { value: 'COVER', label: 'Cover' },
]

const STRATEGIES = ['Manual', 'Momentum', 'Mean reversion', 'Pairs', 'Carry', 'Volatility', 'Event driven', 'Custom']

const FEE_PER_SHARE = 0.0035
const FEE_MIN = 0.35

function statusTone(status: OrderStatus): 'pos' | 'neg' | 'warn' | 'info' | 'flat' {
  if (status === 'FILLED') return 'pos'
  if (status === 'REJECTED') return 'neg'
  if (status === 'CANCELLED') return 'flat'
  return 'info'
}

function sideTone(side: OrderSide): 'pos' | 'neg' {
  return side === 'BUY' || side === 'COVER' ? 'pos' : 'neg'
}

function feeFor(quantity: number): number {
  if (!Number.isFinite(quantity) || quantity <= 0) return 0
  return Math.max(FEE_MIN, quantity * FEE_PER_SHARE)
}

export function OrderBlotter() {
  const { data, live, notify, reload, params } = useTerminal()
  const [orders, setOrders] = useState<PaperOrder[]>([])
  const [ledger, setLedger] = useState<PaperLedgerEntry[]>([])
  const [loading, setLoading] = useState(true)
  const [filter, setFilter] = useState<'ALL' | OrderStatus>('ALL')
  const [strategyFilter, setStrategyFilter] = useState('ALL')
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [busy, setBusy] = useState(false)
  const [corporateOpen, setCorporateOpen] = useState(false)
  const [ticket, setTicket] = useState({
    accountId: params.accountId || data?.accounts.find((item) => item.Type === 'BROKER')?.ID || data?.accounts[0]?.ID || 0,
    symbol: '',
    side: 'BUY' as OrderSide,
    orderType: 'MARKET' as OrderType,
    quantity: '',
    limit: '',
    strategy: 'Manual',
    customStrategy: '',
    notes: '',
  })
  const [dividend, setDividend] = useState({ symbol: '', perShare: '', notes: '' })
  const [ticketError, setTicketError] = useState('')
  const [corporateMsg, setCorporateMsg] = useState('')

  const refresh = useCallback(async (signal?: AbortSignal) => {
    try {
      const [orderList, ledgerList] = await Promise.all([api.listPaperOrders(signal), api.listPaperLedger(signal)])
      const next = orderList ?? []
      setOrders(next)
      setLedger(ledgerList ?? [])
      setSelectedId((current) => (current !== null && next.some((order) => order.id === current) ? current : next[0]?.id ?? null))
    } catch (error) {
      if (error instanceof DOMException && error.name === 'AbortError') return
      setTicketError(error instanceof Error ? error.message : 'Order blotter unavailable')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    const controller = new AbortController()
    void refresh(controller.signal)
    const timer = window.setInterval(() => void refresh(controller.signal), 15_000)
    return () => {
      controller.abort()
      window.clearInterval(timer)
    }
  }, [refresh])

  useEffect(() => {
    if (!ticket.accountId && data?.accounts.length) {
      const fallback = data.accounts.find((item) => item.Type === 'BROKER') ?? data.accounts[0]
      setTicket((current) => ({ ...current, accountId: fallback.ID }))
    }
  }, [data, ticket.accountId])

  const currencies = useMemo(() => new Set(orders.map((order) => order.strategy || 'Manual')), [orders])
  const visibleOrders = useMemo(
    () =>
      orders.filter(
        (order) =>
          (filter === 'ALL' || order.status === filter) &&
          (strategyFilter === 'ALL' || (order.strategy || 'Manual') === strategyFilter),
      ),
    [orders, filter, strategyFilter],
  )
  const strategyRows = useMemo(() => {
    const map = new Map<string, { strategy: string; orders: number; filled: number; realized: number; fees: number }>()
    for (const order of orders) {
      const key = order.strategy || 'Manual'
      const row = map.get(key) ?? { strategy: key, orders: 0, filled: 0, realized: 0, fees: 0 }
      row.orders += 1
      if (order.status === 'FILLED') {
        row.filled += 1
        row.realized += num(order.realized_pnl)
        row.fees += num(order.fees)
      }
      map.set(key, row)
    }
    return [...map.values()].sort((a, b) => Math.abs(b.realized) - Math.abs(a.realized))
  }, [orders])

  if (!data) return null

  const currency = data.base_currency
  const symbol = ticket.symbol.trim().toUpperCase()
  const account = data.accounts.find((item) => item.ID === ticket.accountId)
  const quoteRow = data.screener_rows.find((row) => row.Symbol === symbol)
  const liveQuote = live?.positions.find((position) => position.symbol === symbol)
  const price = liveQuote?.price ?? quoteRow?.Price ?? 0
  const holding = data.holdings.find((item) => item.AccountID === ticket.accountId && item.Symbol === symbol)
  const netShares = holding ? num(holding.Shares) : 0
  const longShares = Math.max(0, netShares)
  const shortShares = Math.max(0, -netShares)
  const quantity = Number.parseFloat(ticket.quantity)
  const validQuantity = Number.isFinite(quantity) && quantity > 0 ? quantity : 0
  const notional = validQuantity * price
  const fee = feeFor(validQuantity)
  const marginRequired = ticket.side === 'SHORT' ? (shortShares + validQuantity) * price * 0.5 + fee : 0
  const requiredCash = ticket.side === 'BUY' || ticket.side === 'COVER' ? notional + fee : ticket.side === 'SHORT' ? marginRequired : 0
  const strategyValue = ticket.strategy === 'Custom' ? ticket.customStrategy.trim() : ticket.strategy
  const selected = orders.find((order) => order.id === selectedId) ?? null

  const submit = async () => {
    setTicketError('')
    if (!account) {
      setTicketError('Select an account')
      return
    }
    if (!symbol) {
      setTicketError('Enter a symbol')
      return
    }
    if (!(validQuantity > 0)) {
      setTicketError('Quantity must be greater than zero')
      return
    }
    if (ticket.orderType === 'LIMIT' && !(Number.parseFloat(ticket.limit) > 0)) {
      setTicketError('Limit price must be greater than zero')
      return
    }
    if (!strategyValue) {
      setTicketError('Name the strategy tag')
      return
    }
    setBusy(true)
    try {
      const order = await api.createPaperOrder({
        accountId: ticket.accountId,
        symbol,
        side: ticket.side,
        orderType: ticket.orderType,
        quantity: validQuantity,
        limitPrice: ticket.orderType === 'LIMIT' ? Number.parseFloat(ticket.limit) : null,
        strategy: strategyValue,
        notes: ticket.notes.trim(),
      })
      setOrders((current) => [order, ...current])
      setSelectedId(order.id)
      setTicket((current) => ({ ...current, quantity: '', limit: '', notes: '' }))
      const lastEvent = order.events?.[order.events.length - 1]
      if (order.status === 'FILLED') {
        notify(`${order.side} ${shares(order.filled_qty)} ${order.symbol} filled @ ${money(order.avg_fill_price, { currency })}`, 'success')
        reload()
      } else if (order.status === 'REJECTED') {
        setTicketError(lastEvent?.message || 'Order rejected')
        notify(`Order rejected · ${lastEvent?.message || 'validation failed'}`, 'error')
      } else {
        notify(`Order working · ${order.symbol} ${order.side}`, 'info')
      }
    } catch (error) {
      const message = error instanceof Error ? error.message : 'Order failed'
      setTicketError(message)
      notify(message, 'error')
    } finally {
      setBusy(false)
    }
  }

  const updateOrder = (updated: PaperOrder) => {
    setOrders((current) => current.map((item) => (item.id === updated.id ? updated : item)))
    setSelectedId(updated.id)
  }

  const cancel = async (order: PaperOrder) => {
    setBusy(true)
    try {
      updateOrder(await api.cancelPaperOrder(order.id))
      notify(`Cancelled order #${order.id}`, 'info')
    } catch (error) {
      notify(error instanceof Error ? error.message : 'Cancel failed', 'error')
    } finally {
      setBusy(false)
    }
  }

  const fill = async (order: PaperOrder) => {
    setBusy(true)
    try {
      updateOrder(await api.fillPaperOrder(order.id))
      notify(`Filled order #${order.id}`, 'success')
      reload()
    } catch (error) {
      notify(error instanceof Error ? error.message : 'Fill failed', 'error')
    } finally {
      setBusy(false)
    }
  }

  const postDividend = async () => {
    setCorporateMsg('')
    const divSymbol = (dividend.symbol || symbol).trim().toUpperCase()
    const perShare = Number.parseFloat(dividend.perShare)
    if (!divSymbol || !(perShare > 0)) {
      setCorporateMsg('Symbol and a positive per-share amount are required')
      return
    }
    setBusy(true)
    try {
      const result = await api.postPaperDividend({ symbol: divSymbol, perShare, notes: dividend.notes.trim() })
      setLedger((current) => [...result.entries, ...current])
      setCorporateMsg(`${result.entries.length} ledger entries · total ${money(result.total, { currency, signed: true })}`)
      notify(`${divSymbol} dividend posted`, 'success')
      setDividend((current) => ({ ...current, perShare: '', notes: '' }))
      reload()
    } catch (error) {
      const message = error instanceof Error ? error.message : 'Dividend failed'
      setCorporateMsg(message)
      notify(message, 'error')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="order-blotter">
      <div className="order-ticket">
        <div className="order-ticket-head">
          <span className="order-ticket-title">New paper ticket</span>
          <Badge tone="warn">PAPER</Badge>
        </div>
        <div className="order-ticket-fields">
          <label className="field">
            <span>Account</span>
            <select
              value={ticket.accountId}
              onChange={(event) => setTicket((current) => ({ ...current, accountId: Number(event.target.value) }))}
            >
              {data.accounts.map((item) => (
                <option key={item.ID} value={item.ID}>{item.Name} · {item.Currency}</option>
              ))}
            </select>
          </label>
          <label className="field">
            <span>Symbol</span>
            <input
              list="paper-symbols"
              value={ticket.symbol}
              onChange={(event) => setTicket((current) => ({ ...current, symbol: event.target.value.toUpperCase() }))}
              placeholder="AAPL"
              autoComplete="off"
              spellCheck={false}
            />
            <datalist id="paper-symbols">
              {data.screener_rows.slice(0, 40).map((row) => (
                <option key={row.Symbol} value={row.Symbol} />
              ))}
            </datalist>
          </label>
          <div className="field">
            <span>Side</span>
            <Segmented options={SIDES} value={ticket.side} onChange={(value) => setTicket((current) => ({ ...current, side: value }))} size="sm" ariaLabel="Order side" />
          </div>
          <div className="field">
            <span>Type</span>
            <Segmented
              options={[
                { value: 'MARKET', label: 'Market' },
                { value: 'LIMIT', label: 'Limit' },
              ]}
              value={ticket.orderType}
              onChange={(value) => setTicket((current) => ({ ...current, orderType: value }))}
              size="sm"
              ariaLabel="Order type"
            />
          </div>
          <div className="field-row">
            <label className="field">
              <span>Quantity</span>
              <input
                value={ticket.quantity}
                onChange={(event) => setTicket((current) => ({ ...current, quantity: event.target.value }))}
                inputMode="decimal"
                placeholder="10"
              />
            </label>
            <label className="field">
              <span>Limit price</span>
              <input
                value={ticket.limit}
                onChange={(event) => setTicket((current) => ({ ...current, limit: event.target.value }))}
                inputMode="decimal"
                placeholder={ticket.orderType === 'LIMIT' ? 'Required' : 'Market'}
                disabled={ticket.orderType !== 'LIMIT'}
              />
            </label>
          </div>
          <div className="field-row">
            <label className="field">
              <span>Strategy tag</span>
              <select value={ticket.strategy} onChange={(event) => setTicket((current) => ({ ...current, strategy: event.target.value }))}>
                {STRATEGIES.map((name) => (
                  <option key={name} value={name}>{name}</option>
                ))}
              </select>
            </label>
            {ticket.strategy === 'Custom' && (
              <label className="field">
                <span>Custom name</span>
                <input
                  value={ticket.customStrategy}
                  onChange={(event) => setTicket((current) => ({ ...current, customStrategy: event.target.value }))}
                  placeholder="e.g. Small-cap carry"
                />
              </label>
            )}
          </div>
          <label className="field">
            <span>Note</span>
            <input
              value={ticket.notes}
              onChange={(event) => setTicket((current) => ({ ...current, notes: event.target.value }))}
              placeholder="Optional ticket note"
            />
          </label>
        </div>

        <div className="order-ticket-summary">
          <span><b>{symbol || '—'}</b> {price > 0 ? money(price, { currency }) : 'no quote'}</span>
          <span>Notional {money(notional, { currency })}</span>
          <span>Fee est. {money(fee, { currency })}</span>
          {ticket.side === 'SHORT' && <span>Initial margin {money(marginRequired, { currency })}</span>}
          {(ticket.side === 'BUY' || ticket.side === 'COVER' || ticket.side === 'SHORT') && (
            <span>Cash {account ? money(account.CashBalance, { currency: account.Currency }) : '—'} · need {money(requiredCash, { currency })}</span>
          )}
          {ticket.side === 'SELL' && <span>Long {shares(longShares)} sh · short {shares(shortShares)} sh</span>}
          {ticket.side === 'COVER' && <span>Short cover capacity {shares(shortShares)} sh</span>}
        </div>
        {ticket.side === 'SELL' && longShares <= 0 && symbol && (
          <p className="order-ticket-warning">No long {symbol} shares. Use SHORT to open the other side.</p>
        )}
        {ticket.side === 'COVER' && shortShares <= 0 && symbol && (
          <p className="order-ticket-warning">No {symbol} short position to cover.</p>
        )}
        {ticketError && <p className="order-ticket-error">{ticketError}</p>}
        <button type="button" className="button primary block" onClick={() => void submit()} disabled={busy}>
          {busy ? <Icon name="refresh" size={15} className="spin" /> : <Icon name="bolt" size={15} />}
          Submit {ticket.side.toLowerCase()} · {strategyValue || 'Manual'}
        </button>
        <p className="order-ticket-note">
          Fills move cash and signed positions. SHORT requires 50% initial margin; COVER buys back the short. Fees are $0.0035/share with a $0.35 minimum.
        </p>
      </div>

      <div className="order-book">
        <div className="order-toolbar">
          <Segmented options={STATUS_FILTERS} value={filter} onChange={setFilter} size="sm" ariaLabel="Order status filter" />
          {currencies.size > 1 && (
            <select className="order-strategy-filter" value={strategyFilter} onChange={(event) => setStrategyFilter(event.target.value)} aria-label="Strategy filter">
              <option value="ALL">All strategies</option>
              {[...currencies].map((name) => (
                <option key={name} value={name}>{name}</option>
              ))}
            </select>
          )}
          <span className="order-count">{visibleOrders.length}/{orders.length} orders</span>
          <button type="button" className="icon-button subtle" onClick={() => void refresh()} title="Refresh orders">
            <Icon name="refresh" size={14} className={loading ? 'spin' : undefined} />
          </button>
          <a className="text-button" href={api.ordersCsvUrl()} download>
            CSV <Icon name="download" size={12} />
          </a>
        </div>

        {strategyRows.length > 0 && (
          <div className="strategy-strip">
            {strategyRows.slice(0, 5).map((row) => (
              <button
                key={row.strategy}
                type="button"
                className={`strategy-chip ${strategyFilter === row.strategy ? 'active' : ''}`}
                onClick={() => setStrategyFilter((current) => (current === row.strategy ? 'ALL' : row.strategy))}
                title={`${row.filled}/${row.orders} filled · fees ${money(row.fees, { currency })}`}
              >
                <span>{row.strategy}</span>
                <b className={`tone-${row.realized > 0 ? 'pos' : row.realized < 0 ? 'neg' : 'flat'}`}>{money(row.realized, { currency, signed: true })}</b>
              </button>
            ))}
          </div>
        )}

        <div className="table-wrap order-table-wrap">
          <table className="data-table compact order-table">
            <thead>
              <tr>
                <th>Time</th>
                <th>Order</th>
                <th>Type</th>
                <th>Strategy</th>
                <th className="num">Qty</th>
                <th className="num">Limit</th>
                <th>Status</th>
                <th className="num">Fill</th>
                <th className="num">Realized</th>
                <th className="actions-col" />
              </tr>
            </thead>
            <tbody>
              {visibleOrders.map((order) => (
                <tr
                  key={order.id}
                  className={`clickable-row ${order.id === selectedId ? 'order-row-selected' : ''}`}
                  onClick={() => setSelectedId(order.id)}
                >
                  <td><span className="cell-sub">{relativeTime(order.created_at)}</span></td>
                  <td>
                    <span className={`order-side tone-${sideTone(order.side)}`}>{order.side}</span>
                    <span className="cell-symbol">{order.symbol}</span>
                    <span className="cell-sub">{order.account_name} · #{order.id}</span>
                  </td>
                  <td>{order.order_type}</td>
                  <td><span className="strategy-tag">{order.strategy || 'Manual'}</span></td>
                  <td className="num">{shares(order.quantity)}</td>
                  <td className="num">{order.limit_price ? money(order.limit_price, { currency }) : 'MKT'}</td>
                  <td><Badge tone={statusTone(order.status)}>{order.status}</Badge></td>
                  <td className="num">
                    {order.avg_fill_price ? money(order.avg_fill_price, { currency }) : '—'}
                    <span className="cell-sub">{shares(order.filled_qty)} filled</span>
                  </td>
                  <td className={`num ${num(order.realized_pnl) > 0 ? 'tone-pos' : num(order.realized_pnl) < 0 ? 'tone-neg' : ''}`}>
                    {order.status === 'FILLED' ? money(order.realized_pnl, { currency, signed: true }) : '—'}
                    {num(order.fees) > 0 && <span className="cell-sub">fee {money(order.fees, { currency })}</span>}
                  </td>
                  <td className="actions-col">
                    {order.status === 'OPEN' && (
                      <div className="row-actions">
                        <button type="button" className="text-button" onClick={(event) => { event.stopPropagation(); void fill(order) }} disabled={busy}>
                          Fill
                        </button>
                        <button type="button" className="text-button danger-text" onClick={(event) => { event.stopPropagation(); void cancel(order) }} disabled={busy}>
                          Cancel
                        </button>
                      </div>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {visibleOrders.length === 0 && (
            <EmptyState icon="inbox" title={loading ? 'Loading blotter' : 'No orders in this filter'} body="Submit a paper ticket to create the first audit event." />
          )}
        </div>

        <div className="order-audit">
          {selected ? (
            <>
              <div className="order-audit-head">
                <span>Audit trail · order #{selected.id}</span>
                <span className="muted">{selected.notes || 'No note'}</span>
              </div>
              <div className="order-audit-list">
                {(selected.events ?? []).map((event) => (
                  <div key={event.id} className="order-audit-row">
                    <span className="order-audit-type">{event.event_type}</span>
                    <span className="order-audit-message">{event.message}</span>
                    <span className="order-audit-time">{relativeTime(event.created_at)}</span>
                  </div>
                ))}
              </div>
            </>
          ) : (
            <span className="muted small">Select an order to inspect its audit trail.</span>
          )}
        </div>

        <details
          className="corporate-actions"
          open={corporateOpen}
          onToggle={(event) => setCorporateOpen((event.target as HTMLDetailsElement).open)}
        >
          <summary>
            <span>Dividends &amp; ledger</span>
            <span className="muted small">{ledger.length} entries</span>
          </summary>
          <div className="corporate-form">
            <label className="field">
              <span>Symbol</span>
              <input
                value={dividend.symbol}
                onChange={(event) => setDividend((current) => ({ ...current, symbol: event.target.value.toUpperCase() }))}
                placeholder={symbol || 'AAPL'}
              />
            </label>
            <label className="field">
              <span>Per share</span>
              <input
                value={dividend.perShare}
                onChange={(event) => setDividend((current) => ({ ...current, perShare: event.target.value }))}
                inputMode="decimal"
                placeholder="0.25"
              />
            </label>
            <label className="field corporate-note">
              <span>Note</span>
              <input
                value={dividend.notes}
                onChange={(event) => setDividend((current) => ({ ...current, notes: event.target.value }))}
                placeholder="Quarterly dividend"
              />
            </label>
            <button type="button" className="button" onClick={() => void postDividend()} disabled={busy}>
              Post dividend
            </button>
          </div>
          {corporateMsg && <p className="order-ticket-error">{corporateMsg}</p>}
          {ledger.length > 0 && (
            <div className="corporate-ledger">
              {ledger.slice(0, 6).map((entry) => (
                <div key={entry.id} className="corporate-row">
                  <span className="corporate-type">{entry.entry_type}</span>
                  <span className="corporate-desc">{entry.description}</span>
                  <span className={`corporate-amount tone-${num(entry.amount) >= 0 ? 'pos' : 'neg'}`}>{money(entry.amount, { currency, signed: true })}</span>
                  <span className="corporate-time">{relativeTime(entry.created_at)}</span>
                </div>
              ))}
            </div>
          )}
        </details>
      </div>
    </div>
  )
}
