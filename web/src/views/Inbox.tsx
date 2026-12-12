import { useMemo, useState, type FormEvent } from 'react'
import { useLocalStorage } from '../hooks'
import { useTerminal } from '../store'
import type { ViewKey } from '../types'
import { Badge, EmptyState, Panel, ViewHeader } from '../components/ui'
import { Icon } from '../components/Icons'
import { Modal } from '../components/Modal'
import { initials, money, pct, relativeTime, scoreTone, tone } from '../format'

type Folder = 'top' | 'inbox' | 'alerts' | 'briefs' | 'sent'
type Priority = 'high' | 'normal' | 'low'

interface MailKpi {
  label: string
  value: string
  tone?: 'pos' | 'neg' | 'flat'
}

interface MailMessage {
  id: string
  folder: Exclude<Folder, 'top'>
  from: string
  role: string
  subject: string
  preview: string
  priority: Priority
  date: string
  body: string[]
  kpis?: MailKpi[]
  tags?: string[]
  action?: { label: string; view: ViewKey }
}

const FOLDERS: { key: Folder; label: string; icon: 'inbox' | 'alert' | 'news' | 'bolt' | 'mail-open' }[] = [
  { key: 'top', label: 'TOP', icon: 'bolt' },
  { key: 'inbox', label: 'INBOX', icon: 'inbox' },
  { key: 'alerts', label: 'ALERTS', icon: 'alert' },
  { key: 'briefs', label: 'BRIEFS', icon: 'news' },
  { key: 'sent', label: 'SENT', icon: 'mail-open' },
]

function minutesAgo(minutes: number): string {
  return new Date(Date.now() - minutes * 60_000).toISOString()
}

export function Inbox() {
  const { data, news, setView, openSymbol, notify } = useTerminal()
  const [folder, setFolder] = useState<Folder>('top')
  const [query, setQuery] = useState('')
  const [read, setRead] = useLocalStorage<string[]>('myrida.web.mail.read', [])
  const [sent, setSent] = useLocalStorage<MailMessage[]>('myrida.web.mail.sent', [])
  const [composeOpen, setComposeOpen] = useState(false)
  const [selectedId, setSelectedId] = useState<string | null>(null)

  const messages = useMemo<MailMessage[]>(() => {
    if (!data) return []
    const summary = data.global_summary
    const risk = data.portfolio_risk
    const currency = summary.BaseCurrency || data.base_currency
    const strategy = data.backtest?.Strategy ?? data.strategies.find((item) => item.ID === data.active_strategy_id)
    const buys = data.screener_rows.filter((row) => row.SignalRank === 3).slice(0, 4)
    const longs = data.screener_rows.filter((row) => row.SignalRank >= 2).slice(0, 5)
    const topHoldings = [...summary.Holdings].sort((a, b) => Number(b.WeightNetWorth) - Number(a.WeightNetWorth)).slice(0, 3)
    const movers = [...summary.Holdings].sort((a, b) => Number(b.DayChangePct) - Number(a.DayChangePct))
    const best = movers[0]
    const worst = movers[movers.length - 1]
    const topNews = news.slice(0, 3)
    const highConcentration = risk.top3_concentration_pct >= 45
    const highVar = risk.var_95_daily_pct >= 2
    const aggressive = risk.risk_regime.includes('AGGRESSIVE')

    const out: MailMessage[] = [
      {
        id: 'morning-brief',
        folder: 'briefs',
        from: 'Desk Strategy',
        role: 'Portfolio command',
        subject: `MORNING BRIEF — ${money(summary.TotalNetWorth, { currency })} book, ${pct(summary.DayChangePct)} today`,
        preview: `${summary.Holdings.length} positions across ${data.accounts.length} accounts. Risk regime: ${risk.risk_regime || 'n/a'}.`,
        priority: 'high',
        date: minutesAgo(4),
        body: [
          `The book is marked at ${money(summary.TotalNetWorth, { currency })} with ${money(summary.TotalCash, { currency })} in cash (${pct(summary.CashPct, false)}). Day P&L is ${money(summary.DayChangeBase, { currency, signed: true })} (${pct(summary.DayChangePct)}).`,
          `Risk desk classifies the book as ${risk.risk_regime || 'unclassified'}. 95% one-day VaR is ${pct(risk.var_95_daily_pct)} (${money(risk.var_95_daily_base, { currency })}), with expected shortfall at ${money(risk.cvar_95_daily_base, { currency })}. Beta versus SPY is ${risk.has_benchmark ? risk.beta_spy.toFixed(2) : 'n/a'}.`,
          topHoldings.length > 0
            ? `Largest weights: ${topHoldings.map((holding) => `${holding.Symbol} ${pct(holding.WeightNetWorth, false, 1)}`).join(' · ')}. Keep an eye on aggregate concentration before adding correlated exposure.`
            : 'No holdings on the book yet. Load the demo desk or add your first account from the Portfolio workspace.',
        ],
        kpis: [
          { label: 'Net worth', value: money(summary.TotalNetWorth, { currency, compact: true }) },
          { label: 'Day P&L', value: money(summary.DayChangeBase, { currency, signed: true, compact: true }), tone: tone(summary.DayChangeBase) },
          { label: 'VaR 95%', value: money(risk.var_95_daily_base, { currency, compact: true }), tone: 'neg' },
          { label: 'Risk regime', value: risk.risk_regime || 'n/a' },
        ],
        tags: ['BRIEF', 'RISK', 'BOOK'],
        action: { label: 'Open overview', view: 'overview' },
      },
      {
        id: 'risk-monitor',
        folder: 'alerts',
        from: 'Risk Desk',
        role: 'Institutional risk',
        subject:
          highConcentration || highVar || aggressive
            ? `RISK ALERT — ${aggressive ? 'concentrated profile' : highVar ? 'elevated tail risk' : 'high top-3 weight'}`
            : 'RISK MONITOR — book inside target bands',
        preview: `VaR ${pct(risk.var_95_daily_pct)} · Top-3 ${pct(risk.top3_concentration_pct, false)} · Effective N ${risk.effective_positions.toFixed(1)}.`,
        priority: highConcentration || highVar || aggressive ? 'high' : 'normal',
        date: minutesAgo(18),
        body: [
          `Historical 95% daily VaR is ${pct(risk.var_95_daily_pct)} of net worth (${money(risk.var_95_daily_base, { currency })}). CVaR / expected shortfall is ${pct(risk.cvar_95_daily_pct)} (${money(risk.cvar_95_daily_base, { currency })}).`,
          `Top-3 concentration is ${pct(risk.top3_concentration_pct, false)} and effective positions are ${risk.effective_positions.toFixed(1)}. Average pairwise correlation across holdings is ${risk.avg_pairwise_corr.toFixed(2)}.`,
          highConcentration
            ? 'Concentration is above the 45% guardrail. Consider trimming the largest position or adding uncorrelated exposure before deploying fresh cash.'
            : 'Concentration and correlation remain inside the current guardrails. No forced action from the risk desk.',
        ],
        kpis: [
          { label: 'VaR 95%', value: pct(risk.var_95_daily_pct), tone: 'neg' },
          { label: 'CVaR 95%', value: pct(risk.cvar_95_daily_pct), tone: 'neg' },
          { label: 'Top-3', value: pct(risk.top3_concentration_pct, false) },
          { label: 'Eff. positions', value: risk.effective_positions.toFixed(1) },
        ],
        tags: ['RISK', 'ALERT'],
        action: { label: 'Review risk panel', view: 'overview' },
      },
      {
        id: 'signal-alert',
        folder: 'alerts',
        from: 'Quant Signal Desk',
        role: 'Strategy scanner',
        subject: `SIGNAL — ${buys.length} fresh BUY trigger${buys.length === 1 ? '' : 's'} · ${longs.length} long signals`,
        preview: buys.length > 0
          ? buys.map((row) => `${row.Symbol} ${row.QuantScore}`).join(' · ')
          : 'No fresh entry triggers on the current screen. Active longs remain in trend.',
        priority: buys.length > 0 ? 'high' : 'normal',
        date: minutesAgo(31),
        body: [
          `The active strategy “${strategy?.Name ?? 'default'}” is being evaluated across ${data.screener_rows.length} instruments. ${buys.length} names printed a fresh BUY trigger today and ${longs.length} are currently long or in trend.`,
          buys.length > 0
            ? `Fresh triggers: ${buys.map((row) => `${row.Symbol} (score ${row.QuantScore}, 1M ${pct(row.Return1MPct)})`).join('; ')}.`
            : 'No fresh triggers fired on this scan. The screener will update automatically as OHLCV warm-up completes.',
          'Signals are research input, not orders. Confirm liquidity, position sizing and event risk before acting.',
        ],
        kpis: buys.slice(0, 4).map((row) => ({ label: row.Symbol, value: `${row.QuantScore} · ${pct(row.DayChangePct)}`, tone: scoreTone(row.QuantScore) })),
        tags: ['SIGNAL', 'QUANT'],
        action: { label: 'Open screener', view: 'discover' },
      },
      {
        id: 'book-pnl',
        folder: 'inbox',
        from: 'Portfolio Accounting',
        role: 'Book & cash',
        subject: `BOOK — ${best ? `${best.Symbol} leads at ${pct(best.DayChangePct)}` : 'positions marked'}${worst && worst !== best ? `, ${worst.Symbol} lags ${pct(worst.DayChangePct)}` : ''}`,
        preview: `${summary.Accounts.length} accounts · ${summary.Holdings.length} positions · cash ${pct(summary.CashPct, false)}.`,
        priority: 'normal',
        date: minutesAgo(46),
        body: [
          `Day P&L is ${money(summary.DayChangeBase, { currency, signed: true })} across ${summary.Holdings.length} positions and ${money(summary.TotalCash, { currency })} cash. Unrealized P&L stands at ${money(summary.TotalUnrealPL, { currency, signed: true })} (${summary.TotalUnrealPLPct !== null ? pct(summary.TotalUnrealPLPct) : 'n/a'}).`,
          best
            ? `Best mover: ${best.Symbol} ${pct(best.DayChangePct)} (${money(best.DayChangeBase, { currency, signed: true })}). Weakest: ${worst?.Symbol ?? '—'} ${pct(worst?.DayChangePct ?? 0)}.`
            : 'No positions to mark. Add holdings from the Portfolio workspace.',
          `Accounts: ${summary.Accounts.map((valuation) => `${valuation.Account.Name} ${money(valuation.TotalBase, { currency, compact: true })}`).join(' · ')}.`,
        ],
        kpis: [
          { label: 'Day P&L', value: money(summary.DayChangeBase, { currency, signed: true, compact: true }), tone: tone(summary.DayChangeBase) },
          { label: 'Unrealized', value: money(summary.TotalUnrealPL, { currency, signed: true, compact: true }), tone: tone(summary.TotalUnrealPL) },
          { label: 'Cash', value: money(summary.TotalCash, { currency, compact: true }) },
          { label: 'Positions', value: String(summary.Holdings.length) },
        ],
        tags: ['BOOK', 'P&L'],
        action: { label: 'Open portfolio', view: 'portfolio' },
      },
      {
        id: 'wire-digest',
        folder: 'briefs',
        from: 'Market Wire',
        role: 'News aggregation',
        subject: `WIRE DIGEST — ${topNews[0]?.title ?? 'Waiting for headlines'}`,
        preview: topNews.map((item) => item.source).join(' · ') || 'The RSS wire has not returned headlines yet.',
        priority: 'normal',
        date: minutesAgo(62),
        body: topNews.length > 0
          ? [
              'Top stories on the wire right now:',
              ...topNews.map((item, index) => `${index + 1}. ${item.title} — ${item.source} (${relativeTime(item.published_at)}).`),
              'Open the news workspace for the full tape, ticker filters and source breakdown.',
            ]
          : ['The market wire is empty or unreachable. Portfolio data is unaffected; retry from the News workspace.'],
        kpis: topNews.map((item) => ({ label: item.source, value: relativeTime(item.published_at) })),
        tags: ['NEWS', 'WIRE'],
        action: { label: 'Open news', view: 'news' },
      },
      {
        id: 'lab-review',
        folder: 'inbox',
        from: 'Quant Lab',
        role: 'Research review',
        subject: data.backtest
          ? `LAB — ${data.backtest.Symbol} / ${strategy?.Name ?? 'strategy'} · alpha ${pct(data.backtest.AlphaPct)}`
          : 'LAB — backtest warming up',
        preview: data.backtest
          ? `Return ${pct(data.backtest.TotalReturnPct)} vs ${pct(data.backtest.BenchmarkReturnPct)} · OOS Sharpe ${data.backtest.OutOfSampleSharpe.toFixed(2)}.`
          : 'The server is loading history for the selected symbol.',
        priority: 'normal',
        date: minutesAgo(88),
        body: data.backtest
          ? [
              `${data.backtest.Symbol} over ${data.backtest.Range}: strategy returned ${pct(data.backtest.TotalReturnPct)} versus buy & hold ${pct(data.backtest.BenchmarkReturnPct)}, producing ${pct(data.backtest.AlphaPct)} alpha.`,
              `Sharpe ${data.backtest.SharpeRatio.toFixed(2)} · max drawdown ${pct(data.backtest.MaxDrawdownPct)} · win rate ${pct(data.backtest.WinRatePct, false)} across ${data.backtest.TotalTrades} trades.`,
              `Walk-forward: in-sample Sharpe ${data.backtest.InSampleSharpe.toFixed(2)}, out-of-sample ${data.backtest.OutOfSampleSharpe.toFixed(2)} (${pct(data.backtest.OutOfSampleRetPct)}). ${data.backtest.OutOfSampleSharpe < 0 ? 'The edge looks fragile out of sample — reduce confidence.' : 'Out-of-sample behavior is constructive.'}`,
            ]
          : ['No completed backtest for the active symbol. Open Quant Lab and run a strategy.'],
        kpis: data.backtest
          ? [
              { label: 'Return', value: pct(data.backtest.TotalReturnPct), tone: tone(data.backtest.TotalReturnPct) },
              { label: 'Alpha', value: pct(data.backtest.AlphaPct), tone: tone(data.backtest.AlphaPct) },
              { label: 'Sharpe', value: data.backtest.SharpeRatio.toFixed(2), tone: tone(data.backtest.SharpeRatio) },
              { label: 'OOS Sharpe', value: data.backtest.OutOfSampleSharpe.toFixed(2), tone: tone(data.backtest.OutOfSampleSharpe) },
            ]
          : undefined,
        tags: ['QUANT', 'LAB'],
        action: { label: 'Open Quant Lab', view: 'quant' },
      },
    ]

    return [...out, ...sent].sort((a, b) => {
      if (a.priority !== b.priority) {
        const rank = { high: 0, normal: 1, low: 2 }
        return rank[a.priority] - rank[b.priority]
      }
      return new Date(b.date).getTime() - new Date(a.date).getTime()
    })
  }, [data, news, sent])

  if (!data) return null

  const readSet = new Set(read)
  const visible = messages.filter((message) => {
    if (folder === 'top' && message.priority !== 'high') return false
    if (folder !== 'top' && folder !== 'inbox' && message.folder !== folder) return false
    if (query) {
      const haystack = `${message.from} ${message.subject} ${message.preview} ${(message.tags ?? []).join(' ')}`.toLowerCase()
      if (!haystack.includes(query.toLowerCase())) return false
    }
    return true
  })

  const selected = visible[0]
  const active = visible.find((message) => message.id === selectedId) ?? selected
  const unreadCount = (target: Folder) =>
    messages.filter((message) => {
      if (readSet.has(message.id)) return false
      if (target === 'top') return message.priority === 'high'
      if (target === 'sent') return false
      if (target === 'inbox') return message.folder !== 'sent'
      return message.folder === target
    }).length

  const markRead = (id: string) => {
    if (readSet.has(id)) return
    setRead([...read, id])
  }

  const selectMessage = (message: MailMessage) => {
    setSelectedId(message.id)
    markRead(message.id)
  }

  const markAllRead = () => {
    setRead(Array.from(new Set([...read, ...messages.map((message) => message.id)])))
    notify('All desk mail marked read', 'info')
  }

  return (
    <div className="view">
      <ViewHeader
        code="MSG"
        title="Desk mail"
        subtitle="Generated from your live book, risk engine, strategy signals and the wire · local drafts"
        live={
          <span className="view-live">
            <span className="live-dot" /> {unreadCount('inbox')} UNREAD
          </span>
        }
        actions={
          <>
            <label className="search-control">
              <Icon name="search" size={14} />
              <input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search mail…" />
            </label>
            <button type="button" className="button" onClick={markAllRead}>
              <Icon name="check" size={15} /> Mark all read
            </button>
            <button type="button" className="button primary" onClick={() => setComposeOpen(true)}>
              <Icon name="edit" size={15} /> Compose
            </button>
          </>
        }
      />

      <div className="mail-layout">
        <nav className="mail-folders" aria-label="Mail folders">
          <span className="mail-folders-caption">MAILBOX</span>
          {FOLDERS.map((item) => {
            const count = unreadCount(item.key)
            return (
              <button
                key={item.key}
                type="button"
                className={`mail-folder ${folder === item.key ? 'active' : ''}`}
                onClick={() => {
                  setFolder(item.key)
                  setSelectedId(null)
                }}
              >
                <Icon name={item.icon} size={15} />
                <span>{item.label}</span>
                {count > 0 && <b>{count}</b>}
              </button>
            )
          })}
          <div className="mail-folder-note">
            <Icon name="info" size={13} />
            <span>Desk mail is generated locally from the REST payload. Compose saves a local draft only.</span>
          </div>
        </nav>

        <section className="mail-list-pane">
          <div className="mail-list-head">
            <span>{FOLDERS.find((item) => item.key === folder)?.label}</span>
            <span className="muted small">{visible.length} messages</span>
          </div>
          <div className="mail-list">
            {visible.length === 0 && (
              <div className="mail-list-empty">
                <Icon name="inbox" size={20} />
                <span>No messages in this folder.</span>
              </div>
            )}
            {visible.map((message) => {
              const isRead = readSet.has(message.id)
              const isActive = active?.id === message.id
              return (
                <button
                  key={message.id}
                  type="button"
                  className={`mail-row ${isRead ? 'read' : 'unread'} ${isActive ? 'active' : ''}`}
                  onClick={() => selectMessage(message)}
                >
                  <span className="mail-avatar">{initials(message.from)}</span>
                  <span className="mail-row-main">
                    <span className="mail-row-top">
                      <b>{message.from}</b>
                      <span className="mail-row-time">{relativeTime(message.date)}</span>
                    </span>
                    <span className="mail-row-subject">{message.subject}</span>
                    <span className="mail-row-preview">{message.preview}</span>
                    <span className="mail-row-tags">
                      {message.priority === 'high' && <Badge tone="neg">HIGH</Badge>}
                      {(message.tags ?? []).slice(0, 3).map((tag) => (
                        <span key={tag} className="mail-tag">{tag}</span>
                      ))}
                    </span>
                  </span>
                  {!isRead && <span className="mail-unread-dot" />}
                </button>
              )
            })}
          </div>
        </section>

        <section className="mail-reader">
          {!active ? (
            <EmptyState icon="inbox" title="No message selected" body="Choose a desk brief from the list." />
          ) : (
            <>
              <header className="mail-reader-head">
                <div className="mail-reader-meta">
                  <span className="mail-avatar large">{initials(active.from)}</span>
                  <div>
                    <div className="mail-reader-from">
                      {active.from} <span>{active.role}</span>
                    </div>
                    <h2>{active.subject}</h2>
                    <div className="mail-reader-time">
                      {new Date(active.date).toLocaleString()} · {relativeTime(active.date)}
                      {active.priority === 'high' && <Badge tone="neg">HIGH PRIORITY</Badge>}
                    </div>
                  </div>
                </div>
                <div className="mail-reader-actions">
                  <button
                    type="button"
                    className="icon-button subtle"
                    onClick={() => {
                      setRead(read.filter((id) => id !== active.id))
                      notify('Marked unread', 'info')
                    }}
                    title="Mark unread"
                  >
                    <Icon name="mail-open" size={15} />
                  </button>
                  {active.action && (
                    <button type="button" className="button" onClick={() => setView(active.action?.view ?? 'overview')}>
                      {active.action.label} <Icon name="arrow-up-right" size={13} />
                    </button>
                  )}
                </div>
              </header>

              <div className="mail-reader-body">
                {active.body.map((paragraph, index) => (
                  <p key={index}>{paragraph}</p>
                ))}

                {active.kpis && active.kpis.length > 0 && (
                  <div className="mail-kpis">
                    {active.kpis.map((kpi) => (
                      <div key={kpi.label} className="mail-kpi">
                        <span>{kpi.label}</span>
                        <b className={kpi.tone ? `tone-${kpi.tone}` : undefined}>{kpi.value}</b>
                      </div>
                    ))}
                  </div>
                )}

                {(active.tags ?? []).length > 0 && (
                  <div className="mail-tags-large">
                    {(active.tags ?? []).map((tag) => (
                      <span key={tag} className="mail-tag">{tag}</span>
                    ))}
                  </div>
                )}

                {active.folder === 'briefs' && data.global_summary.Holdings.length > 0 && (
                  <div className="mail-holdings">
                    <span className="eyebrow">BOOK SNAPSHOT</span>
                    <div className="mail-holding-row">
                      {[...data.global_summary.Holdings]
                        .sort((a, b) => Number(b.WeightNetWorth) - Number(a.WeightNetWorth))
                        .slice(0, 5)
                        .map((holding) => (
                          <button key={holding.Symbol} type="button" className="ticker-chip" onClick={() => openSymbol(holding.Symbol)}>
                            {holding.Symbol} · {pct(holding.DayChangePct)}
                          </button>
                        ))}
                    </div>
                  </div>
                )}
              </div>

              <footer className="mail-reader-foot">
                <span><Icon name="shield" size={13} /> Generated by Myrida Desk · not investment advice</span>
                <span className="muted">Local mailbox · {messages.length} messages</span>
              </footer>
            </>
          )}
        </section>
      </div>

      <ComposeModal
        open={composeOpen}
        onClose={() => setComposeOpen(false)}
        onSave={(message) => {
          setSent([message, ...sent])
          setRead([...read, message.id])
          setComposeOpen(false)
          setFolder('sent')
          notify('Draft saved to SENT (local only)', 'success')
        }}
      />
    </div>
  )
}

function ComposeModal({
  open,
  onClose,
  onSave,
}: {
  open: boolean
  onClose: () => void
  onSave: (message: MailMessage) => void
}) {
  const [to, setTo] = useState('Desk')
  const [subject, setSubject] = useState('')
  const [body, setBody] = useState('')

  const submit = (event: FormEvent) => {
    event.preventDefault()
    if (!subject.trim() || !body.trim()) return
    onSave({
      id: `draft-${Date.now()}`,
      folder: 'sent',
      from: 'You',
      role: 'Local draft',
      subject: subject.trim(),
      preview: body.trim().slice(0, 120),
      priority: 'normal',
      date: new Date().toISOString(),
      body: [`To: ${to}`, ...body.split(/\n+/).map((line) => line.trim()).filter(Boolean)],
      tags: ['DRAFT'],
    })
    setSubject('')
    setBody('')
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="COMPOSE DESK MAIL"
      subtitle="Local draft · no mail server is configured"
      size="lg"
      footer={
        <>
          <button type="button" className="button" onClick={onClose}>Cancel</button>
          <button type="submit" form="compose-form" className="button primary">
            <Icon name="save" size={15} /> Save to SENT
          </button>
        </>
      }
    >
      <form id="compose-form" className="form-grid" onSubmit={submit}>
        <label className="field">
          <span>To</span>
          <input value={to} onChange={(event) => setTo(event.target.value)} />
        </label>
        <label className="field">
          <span>Subject</span>
          <input value={subject} onChange={(event) => setSubject(event.target.value)} placeholder="Desk note…" autoFocus />
        </label>
        <label className="field">
          <span>Message</span>
          <textarea value={body} onChange={(event) => setBody(event.target.value)} rows={8} placeholder="Write your desk note…" />
        </label>
      </form>
    </Modal>
  )
}
