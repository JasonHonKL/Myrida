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
    <Modal open onClose={skip} title="WELCOME TO MYRIDA" subtitle="Start with the demo, or connect your own account" size="lg" className="onboarding-modal">
      <div className="onboarding-hero">
        <div>
          <h3>See the whole desk working in one click.</h3>
          <p>
            Myrida is local-first. The demo loads a complete book and a year of market history so every chart and risk
            metric is live immediately. Prefer your own data? Add an account instead.
          </p>
        </div>
      </div>

      <div className="launch-grid two">
        <article className="launch-card featured">
          <span className="launch-icon"><Icon name="bolt" size={20} /></span>
          <div className="launch-copy">
            <h4>Load the demo desk</h4>
            <p>Four accounts and six positions with a year of history. Reset it anytime from the command palette.</p>
          </div>
          <button type="button" className="button primary block" onClick={() => void loadDemo()} disabled={busy !== null}>
            {busy === 'demo' ? <Icon name="refresh" size={15} className="spin" /> : <Icon name="play" size={15} />}
            {busy === 'demo' ? 'Seeding desk…' : 'Load demo portfolio'}
          </button>
        </article>

        <article className="launch-card">
          <span className="launch-icon"><Icon name="portfolio" size={20} /></span>
          <div className="launch-copy">
            <h4>Use my own account</h4>
            <p>Add a broker or bank account now, then add cash and positions at your own pace.</p>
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
      </div>

      <div className="onboarding-foot">
        <span><Icon name="shield" size={14} /> Local SQLite · nothing leaves this machine</span>
        <div className="onboarding-foot-actions">
          <button
            type="button"
            className="text-button"
            onClick={() => {
              setView('discover')
              skip()
              notify('Market terminal ready — no portfolio needed', 'info')
              reload()
            }}
          >
            Explore markets first <Icon name="arrow-up-right" size={12} />
          </button>
          <button type="button" className="text-button" onClick={skip}>Skip for now</button>
        </div>
      </div>
    </Modal>
  )
}
