import { useState, type FormEvent } from 'react'
import * as api from '../api'
import { useTerminal } from '../store'
import { Icon } from './Icons'
import { Modal } from './Modal'

const CURRENCIES = ['USD', 'EUR', 'GBP', 'JPY', 'HKD', 'CNY', 'CAD', 'AUD', 'SGD', 'CHF']

export function Onboarding() {
  const { data, seedDemo, runAction, setView, notify, reload } = useTerminal()
  const [dismissed, setDismissed] = useState(() => {
    try {
      return localStorage.getItem('myrida.web.onboarding.done') === '1'
    } catch {
      return false
    }
  })
  const [busy, setBusy] = useState<'demo' | 'account' | null>(null)
  const [showForm, setShowForm] = useState(false)
  const [form, setForm] = useState({
    name: 'IBKR',
    type: 'BROKER' as 'BROKER' | 'BANK',
    currency: 'USD',
    cash: '10000',
  })

  if (dismissed) return null
  if (!data || data.onboarded || data.accounts.length > 0) return null

  const skip = () => {
    setDismissed(true)
    try {
      localStorage.setItem('myrida.web.onboarding.done', '1')
    } catch {
      /* ignore */
    }
    void api.updateSettings({ onboarded: true }).catch(() => undefined)
  }

  const loadDemo = async () => {
    setBusy('demo')
    try {
      await seedDemo()
      setDismissed(true)
    } catch {
      /* toast already raised */
    } finally {
      setBusy(null)
    }
  }

  const createAccount = async (event: FormEvent) => {
    event.preventDefault()
    setBusy('account')
    try {
      await runAction('Account created — start adding holdings', () =>
        api.createAccount({
          name: form.name.trim() || 'Broker',
          type: form.type,
          currency: form.currency,
          cash: Number.parseFloat(form.cash) || 0,
        }),
      )
      setDismissed(true)
    } catch {
      /* toast already raised */
    } finally {
      setBusy(null)
    }
  }

  return (
    <Modal open onClose={skip} title="WELCOME TO MYRIDA" subtitle="First-run launchpad · your database is empty" size="lg" className="onboarding-modal">
      <div className="onboarding-hero">
        <div>
          <span className="eyebrow">CLIENT–SERVER TERMINAL</span>
          <h3>One workspace for portfolio, risk, quant research and the wire.</h3>
          <p>
            The web terminal talks directly to <code>myrida-server</code> over REST. Nothing leaves your machine. Pick a
            starting point:
          </p>
        </div>
        <div className="onboarding-stats">
          <span><b>4</b>ACCOUNTS</span>
          <span><b>6</b>HOLDINGS</span>
          <span><b>1Y</b>HISTORY</span>
        </div>
      </div>

      <div className="launch-grid">
        <article className="launch-card featured">
          <span className="launch-icon"><Icon name="bolt" size={20} /></span>
          <div className="launch-copy">
            <h4>Instant tour · demo desk</h4>
            <p>IBKR Pro, Fidelity, Chase and HSBC HKD with NVDA, VOO, MSFT, GLD, AAPL and QQQ, plus 1Y OHLCV history.</p>
            <ul>
              <li>Every KPI, chart and backtest immediately interactive</li>
              <li>Live Yahoo Finance sync replaces seeded prices</li>
              <li>Reset the desk anytime from <code>/reset</code></li>
            </ul>
          </div>
          <button type="button" className="button primary block" onClick={() => void loadDemo()} disabled={busy !== null}>
            {busy === 'demo' ? <Icon name="refresh" size={15} className="spin" /> : <Icon name="play" size={15} />}
            {busy === 'demo' ? 'Seeding desk…' : 'Load demo portfolio'}
          </button>
        </article>

        <article className="launch-card">
          <span className="launch-icon"><Icon name="portfolio" size={20} /></span>
          <div className="launch-copy">
            <h4>Guided setup</h4>
            <p>Start clean with your own broker or bank account. Add holdings and cash after.</p>
            {!showForm ? (
              <button type="button" className="button block" onClick={() => setShowForm(true)}>
                <Icon name="plus" size={15} /> Add first account
              </button>
            ) : (
              <form className="launch-form" onSubmit={(event) => void createAccount(event)}>
                <label>
                  <span>Name</span>
                  <input value={form.name} onChange={(event) => setForm({ ...form, name: event.target.value })} />
                </label>
                <label>
                  <span>Type</span>
                  <select
                    value={form.type}
                    onChange={(event) => setForm({ ...form, type: event.target.value as 'BROKER' | 'BANK' })}
                  >
                    <option value="BROKER">Broker</option>
                    <option value="BANK">Bank</option>
                  </select>
                </label>
                <label>
                  <span>Currency</span>
                  <select value={form.currency} onChange={(event) => setForm({ ...form, currency: event.target.value })}>
                    {CURRENCIES.map((currency) => (
                      <option key={currency} value={currency}>{currency}</option>
                    ))}
                  </select>
                </label>
                <label>
                  <span>Cash</span>
                  <input
                    type="number"
                    min="0"
                    step="0.01"
                    value={form.cash}
                    onChange={(event) => setForm({ ...form, cash: event.target.value })}
                  />
                </label>
                <button type="submit" className="button primary block" disabled={busy !== null}>
                  {busy === 'account' ? <Icon name="refresh" size={15} className="spin" /> : <Icon name="check" size={15} />}
                  Create account
                </button>
              </form>
            )}
          </div>
        </article>

        <article className="launch-card">
          <span className="launch-icon"><Icon name="activity" size={20} /></span>
          <div className="launch-copy">
            <h4>Market terminal first</h4>
            <p>Jump straight into the screener, <code>&lt;DES&gt;</code> candlesticks and the live news wire. No portfolio needed.</p>
            <ul>
              <li>34 curated equities &amp; ETFs</li>
              <li>Live market pulse tape</li>
              <li>Screener warms OHLCV in the background</li>
            </ul>
            <button
              type="button"
              className="button block"
              onClick={() => {
                setView('discover')
                skip()
                notify('Market terminal ready — screener warming up', 'info')
                reload()
              }}
            >
              <Icon name="discover" size={15} /> Explore markets
            </button>
          </div>
        </article>
      </div>

      <div className="onboarding-foot">
        <span><Icon name="shield" size={14} /> Local-first · SQLite · no account, no cloud</span>
        <button type="button" className="text-button" onClick={skip}>Skip for now</button>
      </div>
    </Modal>
  )
}
