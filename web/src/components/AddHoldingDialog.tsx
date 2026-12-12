import { useEffect, useState, type FormEvent } from 'react'
import * as api from '../api'
import { useDebouncedValue } from '../hooks'
import { useTerminal } from '../store'
import type { Account, TickerMatch } from '../types'
import { Icon } from './Icons'
import { Modal } from './Modal'

export function AddHoldingDialog({
  open,
  onClose,
  accounts,
  defaultAccountId,
  defaultSymbol,
}: {
  open: boolean
  onClose: () => void
  accounts: Account[]
  defaultAccountId: number
  defaultSymbol?: string
}) {
  const { runAction, notify, openSymbol } = useTerminal()
  const [accountId, setAccountId] = useState(defaultAccountId)
  const [symbol, setSymbol] = useState(defaultSymbol ?? '')
  const [sharesValue, setSharesValue] = useState('')
  const [avgCost, setAvgCost] = useState('')
  const [results, setResults] = useState<TickerMatch[]>([])
  const [showResults, setShowResults] = useState(false)
  const [busy, setBusy] = useState(false)
  const debounced = useDebouncedValue(symbol, 220)

  useEffect(() => {
    if (!open) return
    setAccountId(defaultAccountId)
    setSymbol(defaultSymbol ?? '')
    setSharesValue('')
    setAvgCost('')
    setResults([])
  }, [open, defaultAccountId, defaultSymbol])

  useEffect(() => {
    if (!open) return
    const term = debounced.trim()
    if (term.length < 1) {
      setResults([])
      return
    }
    const controller = new AbortController()
    api.searchTickers(term, controller.signal).then(setResults).catch(() => setResults([]))
    return () => controller.abort()
  }, [debounced, open])

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    const parsedShares = Number.parseFloat(sharesValue)
    if (!symbol.trim() || !Number.isFinite(parsedShares) || parsedShares <= 0 || !accountId) {
      notify('Enter a valid account, symbol and share count', 'error')
      return
    }
    setBusy(true)
    try {
      const parsedCost = avgCost.trim() === '' ? null : Number.parseFloat(avgCost)
      await runAction(`Added ${symbol.toUpperCase()} to the book`, () =>
        api.upsertHolding({
          accountId,
          symbol: symbol.trim().toUpperCase(),
          shares: parsedShares,
          avgCost: parsedCost !== null && Number.isFinite(parsedCost) ? parsedCost : null,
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
      title="ADD HOLDING"
      subtitle="Buy / transfer a position into an account"
      size="md"
      footer={
        <>
          <button type="button" className="button" onClick={onClose}>Cancel</button>
          <button type="submit" form="add-holding-form" className="button primary" disabled={busy}>
            {busy ? <Icon name="refresh" size={15} className="spin" /> : <Icon name="plus" size={15} />} Add position
          </button>
        </>
      }
    >
      <form id="add-holding-form" className="form-grid" onSubmit={(event) => void submit(event)}>
        <label className="field">
          <span>Account</span>
          <select value={accountId} onChange={(event) => setAccountId(Number(event.target.value))}>
            {accounts.map((account) => (
              <option key={account.ID} value={account.ID}>{account.Name} · {account.Currency}</option>
            ))}
          </select>
        </label>
        <label className="field symbol-field">
          <span>Ticker</span>
          <input
            value={symbol}
            onChange={(event) => {
              setSymbol(event.target.value.toUpperCase())
              setShowResults(true)
            }}
            onFocus={() => setShowResults(true)}
            placeholder="NVDA"
            autoComplete="off"
            spellCheck={false}
          />
          {showResults && results.length > 0 && (
            <div className="autocomplete">
              {results.slice(0, 6).map((result) => (
                <button
                  key={result.Symbol}
                  type="button"
                  className="autocomplete-item"
                  onClick={() => {
                    setSymbol(result.Symbol)
                    setShowResults(false)
                  }}
                >
                  <b>{result.Symbol}</b>
                  <span>{result.Name}</span>
                  <small>{result.Exchange || result.Category}</small>
                </button>
              ))}
            </div>
          )}
        </label>
        <label className="field">
          <span>Shares</span>
          <input
            value={sharesValue}
            onChange={(event) => setSharesValue(event.target.value)}
            inputMode="decimal"
            placeholder="10"
          />
        </label>
        <label className="field">
          <span>Average cost</span>
          <input value={avgCost} onChange={(event) => setAvgCost(event.target.value)} inputMode="decimal" placeholder="Optional" />
        </label>
        <p className="form-hint">
          Average cost is optional. Leave it blank to track market value and day P&amp;L without an unrealized return.
        </p>
      </form>
      {symbol.trim() && (
        <button type="button" className="text-button" onClick={() => openSymbol(symbol.trim())}>
          Research {symbol.trim()} in &lt;DES&gt; first <Icon name="arrow-up-right" size={13} />
        </button>
      )}
    </Modal>
  )
}
