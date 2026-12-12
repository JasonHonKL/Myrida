import { useEffect, useState, type FormEvent } from 'react'
import * as api from '../api'
import { money } from '../format'
import { useTerminal } from '../store'
import type { AlertCondition, PriceAlert } from '../types'
import { Icon } from './Icons'
import { Modal } from './Modal'
import { Segmented } from './ui'

const CONDITIONS: { value: AlertCondition; label: string }[] = [
  { value: 'ABOVE', label: 'Rises above' },
  { value: 'BELOW', label: 'Falls below' },
]

function suggestedTarget(condition: AlertCondition, price: number): string {
  if (!Number.isFinite(price) || price <= 0) return ''
  const factor = condition === 'ABOVE' ? 1.02 : 0.98
  return (price * factor).toFixed(2)
}

function statusTone(alert: PriceAlert): 'neg' | 'warn' | 'pos' | 'flat' {
  if (alert.status === 'TRIGGERED') return 'neg'
  if (alert.status === 'ARMED') return 'pos'
  return 'flat'
}

export function AlertDialog({
  open,
  onClose,
  symbol,
  currentPrice,
  currency,
}: {
  open: boolean
  onClose: () => void
  symbol: string
  currentPrice: number
  currency: string
}) {
  const { data, notify, reload } = useTerminal()
  const [condition, setCondition] = useState<AlertCondition>('ABOVE')
  const [target, setTarget] = useState('')
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState(false)
  const [rowBusy, setRowBusy] = useState<number | null>(null)

  const existing = (data?.price_alerts ?? []).filter((alert) => alert.symbol === symbol)

  useEffect(() => {
    if (!open) return
    setCondition('ABOVE')
    setTarget(suggestedTarget('ABOVE', currentPrice))
    setNote('')
    setBusy(false)
    setRowBusy(null)
  }, [open, symbol, currentPrice])

  const changeCondition = (next: AlertCondition) => {
    setCondition(next)
    setTarget(suggestedTarget(next, currentPrice))
  }

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    const parsed = Number.parseFloat(target)
    if (!Number.isFinite(parsed) || parsed <= 0) {
      notify('Enter a positive target price', 'error')
      return
    }
    setBusy(true)
    try {
      const alert = await api.createPriceAlert({ symbol, condition, target: parsed, note })
      if (alert.status === 'TRIGGERED') {
        notify(`${symbol} is already ${condition === 'ABOVE' ? 'at or above' : 'at or below'} ${money(parsed, { currency })} — alert fired immediately`, 'info')
      } else {
        notify(`${symbol} alert armed: ${condition === 'ABOVE' ? 'above' : 'below'} ${money(parsed, { currency })}`, 'success')
      }
      setTarget(suggestedTarget(condition, currentPrice))
      setNote('')
      onClose()
      reload()
    } catch (error) {
      notify(error instanceof Error ? error.message : 'Could not create price alert', 'error')
    } finally {
      setBusy(false)
    }
  }

  const remove = async (alert: PriceAlert) => {
    setRowBusy(alert.id)
    try {
      await api.deletePriceAlert(alert.id)
      notify(`${alert.symbol} alert deleted`, 'info')
      reload()
    } catch (error) {
      notify(error instanceof Error ? error.message : 'Could not delete alert', 'error')
    } finally {
      setRowBusy(null)
    }
  }

  const rearm = async (alert: PriceAlert) => {
    setRowBusy(alert.id)
    try {
      await api.rearmPriceAlert(alert.id)
      notify(`${alert.symbol} alert re-armed`, 'success')
      reload()
    } catch (error) {
      notify(error instanceof Error ? error.message : 'Could not re-arm alert', 'error')
    } finally {
      setRowBusy(null)
    }
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title={`PRICE ALERT · ${symbol}`}
      subtitle="Evaluated on every quote sync · fires once until re-armed"
      size="md"
      footer={
        <>
          <button type="button" className="button" onClick={onClose}>Close</button>
          <button type="submit" form="price-alert-form" className="button primary" disabled={busy}>
            {busy ? <Icon name="refresh" size={15} className="spin" /> : <Icon name="alert" size={15} />} Arm alert
          </button>
        </>
      }
    >
      <form id="price-alert-form" className="form-grid" onSubmit={(event) => void submit(event)}>
        <div className="field">
          <span>Condition</span>
          <Segmented options={CONDITIONS} value={condition} onChange={changeCondition} ariaLabel="Alert condition" />
        </div>
        <label className="field">
          <span>Target price ({currency})</span>
          <input
            value={target}
            onChange={(event) => setTarget(event.target.value)}
            inputMode="decimal"
            placeholder={suggestedTarget(condition, currentPrice) || '0.00'}
            autoFocus
          />
        </label>
        <label className="field">
          <span>Note</span>
          <input value={note} onChange={(event) => setNote(event.target.value)} placeholder="Optional thesis or reminder" maxLength={280} />
        </label>
        <p className="form-hint">
          Last {money(currentPrice, { currency })}. The server checks this level on every market sync and pushes a live
          alert over SSE. Triggered alerts stay in the book until you delete or re-arm them.
        </p>
      </form>

      <div className="alert-manage">
        <div className="alert-manage-head">
          <span>Alerts on {symbol}</span>
          <small>{existing.length === 0 ? 'none yet' : `${existing.length} tracked`}</small>
        </div>
        {existing.length === 0 ? (
          <p className="muted small">No price alerts for this symbol. Set a level above.</p>
        ) : (
          <div className="alert-manage-list">
            {existing.map((alert) => (
              <div key={alert.id} className={`alert-manage-row status-${alert.status.toLowerCase()}`}>
                <span className={`alert-dot tone-${statusTone(alert) === 'pos' ? 'pos' : statusTone(alert) === 'neg' ? 'neg' : 'flat'}`} />
                <span className="alert-manage-copy">
                  <b>
                    {alert.condition === 'ABOVE' ? 'Above' : 'Below'} {money(alert.target, { currency })}
                    <span className={`badge badge-${statusTone(alert)}`}>{alert.status}</span>
                  </b>
                  <small>
                    {alert.note || 'No note'}
                    {alert.status === 'TRIGGERED' && alert.triggered_price
                      ? ` · fired at ${money(alert.triggered_price, { currency })}`
                      : alert.last_price
                        ? ` · last ${money(alert.last_price, { currency })}`
                        : ''}
                  </small>
                </span>
                {alert.status === 'TRIGGERED' ? (
                  <button type="button" className="icon-button subtle" onClick={() => void rearm(alert)} disabled={rowBusy === alert.id} title="Re-arm alert">
                    <Icon name="refresh" size={14} className={rowBusy === alert.id ? 'spin' : ''} />
                  </button>
                ) : null}
                <button type="button" className="icon-button subtle danger" onClick={() => void remove(alert)} disabled={rowBusy === alert.id} title="Delete alert">
                  <Icon name="trash" size={14} />
                </button>
              </div>
            ))}
          </div>
        )}
        <p className="muted small">
          {data ? `${(data.price_alerts ?? []).filter((alert) => alert.status === 'TRIGGERED').length} triggered across the desk` : ''}
        </p>
      </div>
    </Modal>
  )
}
