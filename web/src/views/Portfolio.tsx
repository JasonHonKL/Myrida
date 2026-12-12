import { useDeferredValue, useEffect, useMemo, useState, type FormEvent } from 'react'
import * as api from '../api'
import { useTerminal } from '../store'
import type { Account, HoldingRow } from '../types'
import { Badge, BlockSparkline, EmptyState, Panel, Segmented, ViewHeader } from '../components/ui'
import { Icon } from '../components/Icons'
import { Modal } from '../components/Modal'
import { AddHoldingDialog } from '../components/AddHoldingDialog'
import { dateLabel, money, num, pct, shares, tone } from '../format'

const CURRENCIES = ['USD', 'EUR', 'GBP', 'JPY', 'HKD', 'CNY', 'CAD', 'AUD', 'SGD', 'CHF']

type SortKey = 'symbol' | 'value' | 'day' | 'weight' | 'pl'
type Dialog =
  | { kind: 'addHolding'; symbol?: string }
  | { kind: 'editHolding'; row: HoldingRow }
  | { kind: 'cash'; account: Account }
  | { kind: 'addAccount' }
  | null

interface ConfirmState {
  title: string
  body: string
  confirmLabel: string
  action: () => Promise<unknown>
}

export function Portfolio() {
  const { data, params, updateParams, openSymbol, toggleWatch, runAction, notify } = useTerminal()
  const [dialog, setDialog] = useState<Dialog>(null)
  const [confirm, setConfirm] = useState<ConfirmState | null>(null)
  const [query, setQuery] = useState('')
  const deferredQuery = useDeferredValue(query)
  const [sortKey, setSortKey] = useState<SortKey>('value')
  const [sortDir, setSortDir] = useState<'asc' | 'desc'>('desc')

  if (!data) return null

  const summary = data.scoped_summary
  const currency = summary.BaseCurrency || data.base_currency
  const watchSet = useMemo(() => new Set(Object.keys(data.watchlist)), [data.watchlist])

  const holdings = useMemo(() => {
    const term = deferredQuery.trim().toLowerCase()
    const rows = summary.Holdings.filter(
      (row) => !term || row.Symbol.toLowerCase().includes(term) || row.Name.toLowerCase().includes(term),
    )
    const direction = sortDir === 'asc' ? 1 : -1
    return rows.sort((a, b) => {
      switch (sortKey) {
        case 'symbol':
          return a.Symbol.localeCompare(b.Symbol) * direction
        case 'day':
          return (num(a.DayChangePct) - num(b.DayChangePct)) * direction
        case 'weight':
          return (num(a.WeightNetWorth) - num(b.WeightNetWorth)) * direction
        case 'pl':
          return (num(a.UnrealizedPL) - num(b.UnrealizedPL)) * direction
        default:
          return (num(a.ValueBase) - num(b.ValueBase)) * direction
      }
    })
  }, [summary, deferredQuery, sortKey, sortDir])

  const changeSort = (key: SortKey) => {
    if (key === sortKey) setSortDir((current) => (current === 'asc' ? 'desc' : 'asc'))
    else {
      setSortKey(key)
      setSortDir('desc')
    }
  }

  const requestDeleteHolding = (row: HoldingRow) => {
    setConfirm({
      title: `Delete ${row.Symbol}?`,
      body:
        row.LotCount > 1
          ? `${row.Symbol} is aggregated across ${row.LotCount} lots. Deleting is disabled for aggregated rows — edit the individual account instead.`
          : `Remove ${shares(row.Shares)} shares of ${row.Symbol} from ${row.AccountName}. This cannot be undone.`,
      confirmLabel: 'Delete position',
      action: () => api.deleteHolding(row.HoldingID),
    })
  }

  const requestDeleteAccount = (account: Account) => {
    setConfirm({
      title: `Delete ${account.Name}?`,
      body: 'The account and all of its holdings will be removed. Portfolio snapshots are kept.',
      confirmLabel: 'Delete account',
      action: () => api.deleteAccount(account.ID),
    })
  }

  const confirmAction = async () => {
    if (!confirm) return
    try {
      await runAction(confirm.title.startsWith('Delete') ? 'Deleted' : 'Updated', confirm.action)
      setConfirm(null)
    } catch {
      /* toast already raised */
    }
  }

  return (
    <div className="view">
      <ViewHeader
        code="PORT"
        title="Portfolio book"
        subtitle={`${summary.FilterName || 'All accounts'} · ${data.accounts.length} accounts · ${summary.Holdings.length} positions`}
        actions={
          <>
            <label className="select-control">
              <Icon name="portfolio" size={14} />
              <select
                value={params.accountId}
                onChange={(event) => updateParams({ accountId: Number(event.target.value) })}
                aria-label="Account filter"
              >
                <option value={0}>All accounts</option>
                {data.accounts.map((account) => (
                  <option key={account.ID} value={account.ID}>{account.Name} · {account.Currency}</option>
                ))}
              </select>
            </label>
            <button type="button" className="button" onClick={() => setDialog({ kind: 'addAccount' })}>
              <Icon name="plus" size={15} /> Account
            </button>
            <button type="button" className="button primary" onClick={() => setDialog({ kind: 'addHolding' })} disabled={data.accounts.length === 0}>
              <Icon name="plus" size={15} /> Holding
            </button>
          </>
        }
      />

      <div className="portfolio-summary">
        <div className="portfolio-net">
          <span className="eyebrow">SCOPED NET WORTH</span>
          <b>{money(summary.TotalNetWorth, { currency })}</b>
          <span className={`tone-${tone(summary.DayChangePct)}`}>
            {money(summary.DayChangeBase, { currency, signed: true })} · {pct(summary.DayChangePct)} today
          </span>
        </div>
        <div className="portfolio-split">
          <span><small>CASH</small><b>{money(summary.TotalCash, { currency })}</b><em>{pct(summary.CashPct, false)}</em></span>
          <span><small>INVESTED</small><b>{money(summary.TotalInvested, { currency })}</b><em>{pct(summary.InvestedPct, false)}</em></span>
          <span><small>UNREALIZED</small><b className={`tone-${tone(summary.TotalUnrealPL)}`}>{money(summary.TotalUnrealPL, { currency, signed: true })}</b><em>{summary.TotalUnrealPLPct !== null ? pct(summary.TotalUnrealPLPct) : '—'}</em></span>
        </div>
      </div>

      <div className="account-grid">
        {data.accounts.map((account) => {
          const valuation = summary.Accounts.find((item) => item.Account.ID === account.ID)
          const active = params.accountId === account.ID
          return (
            <article key={account.ID} className={`account-card ${active ? 'active' : ''}`}>
              <button
                type="button"
                className="account-card-main"
                onClick={() => updateParams({ accountId: active ? 0 : account.ID })}
                title={active ? 'Clear account filter' : `Filter to ${account.Name}`}
              >
                <div className="account-card-head">
                  <span className="account-name">{account.Name}</span>
                  <Badge tone={account.Type === 'BROKER' ? 'info' : 'flat'}>{account.Type}</Badge>
                </div>
                <div className="account-value">{money(valuation?.TotalBase ?? account.CashBalance, { currency })}</div>
                <div className="account-meta">
                  <span>Cash {money(valuation?.CashBase ?? account.CashBalance, { currency, compact: true })}</span>
                  <span>Invested {money(valuation?.InvestedBase ?? 0, { currency, compact: true })}</span>
                </div>
                <div className="account-foot">
                  <span className={`tone-${tone(valuation?.DayChange ?? 0)}`}>
                    {money(valuation?.DayChange ?? 0, { currency, signed: true })}
                  </span>
                  <span className="muted">{pct(valuation?.WeightPct ?? 0, false, 1)} of book</span>
                </div>
              </button>
              <div className="account-actions">
                <button type="button" className="icon-button subtle" onClick={() => setDialog({ kind: 'cash', account })} title="Update cash">
                  <Icon name="edit" size={14} />
                </button>
                <button type="button" className="icon-button subtle danger" onClick={() => requestDeleteAccount(account)} title="Delete account">
                  <Icon name="trash" size={14} />
                </button>
              </div>
            </article>
          )
        })}
        <button type="button" className="account-card account-add" onClick={() => setDialog({ kind: 'addAccount' })}>
          <Icon name="plus" size={20} />
          <span>Add account</span>
          <small>Broker or bank · any ISO currency</small>
        </button>
      </div>

      <Panel
        title="Holdings"
        code="BOOK"
        subtitle={`${holdings.length} rows${query ? ` matching “${query}”` : ''}`}
        flush
        actions={
          <div className="table-toolbar">
            <label className="search-control">
              <Icon name="search" size={14} />
              <input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Filter symbol or name…" />
            </label>
            <button type="button" className="button" onClick={() => setDialog({ kind: 'addHolding' })} disabled={data.accounts.length === 0}>
              <Icon name="plus" size={14} /> Add
            </button>
          </div>
        }
      >
        {holdings.length === 0 ? (
          <EmptyState
            icon="portfolio"
            title={query ? 'No matching holdings' : 'No positions yet'}
            body={query ? 'Clear the filter or add a new position.' : 'Add your first holding to start tracking P&L, risk and allocation.'}
            action={
              <button type="button" className="button primary" onClick={() => setDialog({ kind: 'addHolding' })} disabled={data.accounts.length === 0}>
                <Icon name="plus" size={15} /> Add holding
              </button>
            }
          />
        ) : (
          <div className="table-wrap">
            <table className="data-table holdings-table">
              <thead>
                <tr>
                  <th className="sortable" onClick={() => changeSort('symbol')}>Symbol {sortKey === 'symbol' && (sortDir === 'asc' ? '↑' : '↓')}</th>
                  <th>Account</th>
                  <th className="num">Shares</th>
                  <th className="num">Avg cost</th>
                  <th className="num">Last</th>
                  <th className="num sortable" onClick={() => changeSort('day')}>Day {sortKey === 'day' && (sortDir === 'asc' ? '↑' : '↓')}</th>
                  <th className="num sortable" onClick={() => changeSort('value')}>Value {sortKey === 'value' && (sortDir === 'asc' ? '↑' : '↓')}</th>
                  <th className="num sortable" onClick={() => changeSort('weight')}>Weight {sortKey === 'weight' && (sortDir === 'asc' ? '↑' : '↓')}</th>
                  <th className="num sortable" onClick={() => changeSort('pl')}>Unrealized {sortKey === 'pl' && (sortDir === 'asc' ? '↑' : '↓')}</th>
                  <th>Trend</th>
                  <th className="actions-col" />
                </tr>
              </thead>
              <tbody>
                {holdings.map((row) => {
                  const watched = watchSet.has(row.Symbol)
                  return (
                    <tr key={`${row.Symbol}-${row.HoldingID}-${row.AccountID}`}>
                      <td>
                        <button type="button" className="cell-link" onClick={() => openSymbol(row.Symbol)}>
                          <span className="cell-symbol">{row.Symbol}</span>
                          <span className="cell-sub">{row.Name}</span>
                        </button>
                      </td>
                      <td><span className="cell-sub">{row.AccountName}{row.LotCount > 1 ? ` · ${row.LotCount} lots` : ''}</span></td>
                      <td className="num">{shares(row.Shares)}</td>
                      <td className="num">{row.AvgCost !== null ? money(row.AvgCost, { currency: row.QuoteCurrency }) : '—'}</td>
                      <td className="num">{row.HasQuote ? money(row.LatestPrice, { currency: row.QuoteCurrency }) : '—'}</td>
                      <td className={`num tone-${tone(row.DayChangePct)}`}>
                        {pct(row.DayChangePct)}
                        <span className="cell-sub">{money(row.DayChangeBase, { currency, signed: true, compact: true })}</span>
                      </td>
                      <td className="num">{money(row.ValueBase, { currency })}</td>
                      <td className="num">{pct(row.WeightNetWorth, false, 1)}</td>
                      <td className={`num tone-${tone(row.UnrealizedPL)}`}>
                        {money(row.UnrealizedPL, { currency, signed: true })}
                        <span className="cell-sub">{row.UnrealizedPLPct !== null ? pct(row.UnrealizedPLPct) : '—'}</span>
                      </td>
                      <td><BlockSparkline blocks={data.holding_sparklines[row.Symbol] ?? ''} tone={tone(row.DayChangePct)} /></td>
                      <td className="actions-col">
                        <div className="row-actions">
                          <button
                            type="button"
                            className={`icon-button subtle ${watched ? 'starred' : ''}`}
                            onClick={() => void toggleWatch(row.Symbol, row.Name)}
                            title={watched ? 'Remove from watchlist' : 'Add to watchlist'}
                          >
                            <Icon name={watched ? 'star-filled' : 'star'} size={14} />
                          </button>
                          <button
                            type="button"
                            className="icon-button subtle"
                            onClick={() => setDialog({ kind: 'editHolding', row })}
                            disabled={row.HoldingID <= 0}
                            title={row.HoldingID > 0 ? 'Edit lot' : 'Aggregated row — open the account to edit'}
                          >
                            <Icon name="edit" size={14} />
                          </button>
                          <button
                            type="button"
                            className="icon-button subtle danger"
                            onClick={() => requestDeleteHolding(row)}
                            disabled={row.HoldingID <= 0}
                            title="Delete lot"
                          >
                            <Icon name="trash" size={14} />
                          </button>
                        </div>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
      </Panel>

      <div className="portfolio-foot-grid">
        <Panel title="Cash & deposits" code="CASH" flush>
          <div className="cash-list">
            {summary.Accounts.map((valuation) => (
              <div key={valuation.Account.ID} className="cash-row">
                <span>
                  <b>{valuation.Account.Name}</b>
                  <small>{valuation.Account.Currency} · updated {dateLabel(valuation.Account.UpdatedAt)}</small>
                </span>
                <span className="cash-amount">
                  <b>{money(valuation.CashBase, { currency })}</b>
                  <small>{money(valuation.Account.CashBalance, { currency: valuation.Account.Currency })} native</small>
                </span>
                <button type="button" className="icon-button subtle" onClick={() => setDialog({ kind: 'cash', account: valuation.Account })} title="Update cash">
                  <Icon name="edit" size={14} />
                </button>
              </div>
            ))}
          </div>
        </Panel>

        <Panel title="Booking rules" code="NOTE" className="note-panel">
          <ul className="note-list">
            <li>Cash and market values are converted to <b>{currency}</b> using live FX quotes.</li>
            <li>Average cost is optional; unrealized P&amp;L appears once a cost basis is present.</li>
            <li>Aggregated rows combine multiple lots from different brokers.</li>
            <li>Quotes refresh from Yahoo Finance; timestamps reflect the last server sync.</li>
          </ul>
          <div className="note-foot">
            <span><Icon name="clock" size={13} /> Last quote {summary.LastQuoteTime ? new Date(summary.LastQuoteTime).toLocaleString() : '—'}</span>
            <span className="muted">Server {data.server_addr}</span>
          </div>
        </Panel>
      </div>

      <AddHoldingDialog
        open={dialog?.kind === 'addHolding'}
        defaultSymbol={dialog?.kind === 'addHolding' ? dialog.symbol : undefined}
        accounts={data.accounts}
        defaultAccountId={params.accountId || data.accounts[0]?.ID || 0}
        onClose={() => setDialog(null)}
      />
      <EditHoldingDialog
        open={dialog?.kind === 'editHolding'}
        row={dialog?.kind === 'editHolding' ? dialog.row : null}
        onClose={() => setDialog(null)}
      />
      <CashDialog
        open={dialog?.kind === 'cash'}
        account={dialog?.kind === 'cash' ? dialog.account : null}
        onClose={() => setDialog(null)}
      />
      <AccountDialog open={dialog?.kind === 'addAccount'} onClose={() => setDialog(null)} />

      <Modal
        open={confirm !== null}
        onClose={() => setConfirm(null)}
        title={confirm?.title ?? ''}
        subtitle="Destructive action"
        size="sm"
        footer={
          <>
            <button type="button" className="button" onClick={() => setConfirm(null)}>Cancel</button>
            <button type="button" className="button danger" onClick={() => void confirmAction()}>{confirm?.confirmLabel}</button>
          </>
        }
      >
        <p className="confirm-copy">{confirm?.body}</p>
      </Modal>
    </div>
  )
}

function EditHoldingDialog({ open, onClose, row }: { open: boolean; onClose: () => void; row: HoldingRow | null }) {
  const { runAction, notify } = useTerminal()
  const [sharesValue, setSharesValue] = useState('')
  const [avgCost, setAvgCost] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (!row) return
    setSharesValue(String(num(row.Shares)))
    setAvgCost(row.AvgCost !== null ? String(num(row.AvgCost)) : '')
  }, [row])

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    if (!row) return
    const parsed = Number.parseFloat(sharesValue)
    if (!Number.isFinite(parsed) || parsed <= 0) {
      notify('Shares must be greater than zero', 'error')
      return
    }
    setBusy(true)
    try {
      const cost = avgCost.trim() === '' ? null : Number.parseFloat(avgCost)
      await runAction(`Updated ${row.Symbol}`, () =>
        api.updateHolding(row.HoldingID, parsed, cost !== null && Number.isFinite(cost) ? cost : null),
      )
      onClose()
    } catch {
      /* toast */
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title={row ? `EDIT ${row.Symbol}` : 'EDIT HOLDING'}
      subtitle={row ? `${row.AccountName} · lot #${row.HoldingID}` : undefined}
      size="sm"
      footer={
        <>
          <button type="button" className="button" onClick={onClose}>Cancel</button>
          <button type="submit" form="edit-holding-form" className="button primary" disabled={busy}>
            {busy ? <Icon name="refresh" size={15} className="spin" /> : <Icon name="save" size={15} />} Save
          </button>
        </>
      }
    >
      <form id="edit-holding-form" className="form-grid" onSubmit={(event) => void submit(event)}>
        <label className="field">
          <span>Shares</span>
          <input value={sharesValue} onChange={(event) => setSharesValue(event.target.value)} inputMode="decimal" />
        </label>
        <label className="field">
          <span>Average cost</span>
          <input value={avgCost} onChange={(event) => setAvgCost(event.target.value)} inputMode="decimal" placeholder="Optional" />
        </label>
      </form>
    </Modal>
  )
}

function CashDialog({ open, onClose, account }: { open: boolean; onClose: () => void; account: Account | null }) {
  const { runAction } = useTerminal()
  const [cash, setCash] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (account) setCash(String(num(account.CashBalance)))
  }, [account])

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    if (!account) return
    const parsed = Number.parseFloat(cash)
    if (!Number.isFinite(parsed)) return
    setBusy(true)
    try {
      await runAction(`${account.Name} cash updated`, () => api.updateAccount(account, parsed))
      onClose()
    } catch {
      /* toast */
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title={account ? `UPDATE ${account.Name.toUpperCase()} CASH` : 'UPDATE CASH'}
      subtitle={account ? `${account.Currency} · ${account.Type}` : undefined}
      size="sm"
      footer={
        <>
          <button type="button" className="button" onClick={onClose}>Cancel</button>
          <button type="submit" form="cash-form" className="button primary" disabled={busy}>
            {busy ? <Icon name="refresh" size={15} className="spin" /> : <Icon name="save" size={15} />} Update cash
          </button>
        </>
      }
    >
      <form id="cash-form" className="form-grid" onSubmit={(event) => void submit(event)}>
        <label className="field">
          <span>Cash balance ({account?.Currency ?? 'USD'})</span>
          <input value={cash} onChange={(event) => setCash(event.target.value)} inputMode="decimal" autoFocus />
        </label>
        <p className="form-hint">This is the settled cash balance in the account's native currency.</p>
      </form>
    </Modal>
  )
}

function AccountDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const { runAction } = useTerminal()
  const [form, setForm] = useState({ name: '', type: 'BROKER' as 'BROKER' | 'BANK', currency: 'USD', cash: '0' })
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (open) setForm({ name: '', type: 'BROKER', currency: 'USD', cash: '0' })
  }, [open])

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    if (!form.name.trim()) return
    setBusy(true)
    try {
      await runAction(`Account ${form.name.trim()} created`, () =>
        api.createAccount({
          name: form.name.trim(),
          type: form.type,
          currency: form.currency,
          cash: Number.parseFloat(form.cash) || 0,
        }),
      )
      onClose()
    } catch {
      /* toast */
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="ADD ACCOUNT"
      subtitle="Broker, bank, or multi-currency cash account"
      size="sm"
      footer={
        <>
          <button type="button" className="button" onClick={onClose}>Cancel</button>
          <button type="submit" form="account-form" className="button primary" disabled={busy}>
            {busy ? <Icon name="refresh" size={15} className="spin" /> : <Icon name="plus" size={15} />} Create account
          </button>
        </>
      }
    >
      <form id="account-form" className="form-grid" onSubmit={(event) => void submit(event)}>
        <label className="field">
          <span>Name</span>
          <input value={form.name} onChange={(event) => setForm({ ...form, name: event.target.value })} placeholder="e.g. IBKR Pro" autoFocus />
        </label>
        <div className="field-row">
          <label className="field">
            <span>Type</span>
            <Segmented
              options={[
                { value: 'BROKER', label: 'Broker' },
                { value: 'BANK', label: 'Bank' },
              ]}
              value={form.type}
              onChange={(value) => setForm({ ...form, type: value })}
              size="sm"
            />
          </label>
          <label className="field">
            <span>Currency</span>
            <select value={form.currency} onChange={(event) => setForm({ ...form, currency: event.target.value })}>
              {CURRENCIES.map((currency) => (
                <option key={currency} value={currency}>{currency}</option>
              ))}
            </select>
          </label>
        </div>
        <label className="field">
          <span>Starting cash</span>
          <input value={form.cash} onChange={(event) => setForm({ ...form, cash: event.target.value })} inputMode="decimal" />
        </label>
      </form>
    </Modal>
  )
}
