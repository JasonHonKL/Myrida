import { useMemo } from 'react'
import { useTerminal } from '../store'
import type { TimeRange } from '../types'
import { AllocationBar, Gauge, LineChart } from '../components/charts'
import { Badge, BlockSparkline, Delta, EmptyState, Kpi, Panel, ScoreBar, Segmented, ViewHeader } from '../components/ui'
import { Icon } from '../components/Icons'
import { money, num, pct, scoreTone, shares, tone } from '../format'

const RANGES: { value: TimeRange; label: string }[] = [
  { value: '1W', label: '1W' },
  { value: '1M', label: '1M' },
  { value: '1Y', label: '1Y' },
  { value: 'ALL', label: 'ALL' },
]

const ALLOC_COLORS = ['var(--accent)', 'var(--blue)', 'var(--purple)', 'var(--teal)', 'var(--gold)', 'var(--muted)']

export function Overview() {
  const { data, params, updateParams, openSymbol, setView, setRange, toggleWatch } = useTerminal()
  if (!data) return null

  const summary = data.scoped_summary
  const history = data.scoped_history
  const risk = data.portfolio_risk
  const currency = summary.BaseCurrency || data.base_currency

  const chart = useMemo(() => {
    const points = history.Points
    return {
      labels: points.map((point) => point.DateStr),
      values: points.map((point) => num(point.Value)),
    }
  }, [history])

  const allocation = useMemo(() => {
    const holdings = [...summary.Holdings].sort((a, b) => num(b.ValueBase) - num(a.ValueBase)).slice(0, 5)
    const items = [
      { label: 'Cash', value: num(summary.TotalCash), color: 'var(--muted)' },
      ...holdings.map((holding, index) => ({
        label: holding.Symbol,
        value: num(holding.ValueBase),
        color: ALLOC_COLORS[(index + 1) % ALLOC_COLORS.length],
      })),
    ]
    const allocated = items.reduce((sum, item) => sum + item.value, 0)
    const rest = Math.max(0, num(summary.TotalInvested) - (allocated - num(summary.TotalCash)))
    if (rest > 0) items.push({ label: 'Other', value: rest, color: 'var(--border-strong)' })
    return items
  }, [summary])

  const topHoldings = useMemo(
    () => [...summary.Holdings].sort((a, b) => num(b.ValueBase) - num(a.ValueBase)).slice(0, 6),
    [summary],
  )

  const watchSet = useMemo(() => new Set(Object.keys(data.watchlist)), [data.watchlist])

  const signals = useMemo(
    () =>
      [...data.screener_rows]
        .filter((row) => row.HasData)
        .sort((a, b) => b.SignalRank - a.SignalRank || b.QuantScore - a.QuantScore)
        .slice(0, 5),
    [data.screener_rows],
  )

  const mover = useMemo(
    () => [...summary.Holdings].sort((a, b) => num(b.DayChangePct) - num(a.DayChangePct))[0],
    [summary],
  )

  return (
    <div className="view">
      <ViewHeader
        code="OVW"
        title="Executive overview"
        subtitle={`${summary.FilterName || 'All accounts'} · ${history.Range} trajectory · ${currency}`}
        live={
          <span className="view-live">
            <span className="live-dot" /> {data.refreshing ? 'SYNCING MARKET' : 'LIVE BOOK'}
          </span>
        }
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
                  <option key={account.ID} value={account.ID}>
                    {account.Name} · {account.Currency}
                  </option>
                ))}
              </select>
            </label>
            <Segmented options={RANGES} value={params.range} onChange={setRange} size="sm" ariaLabel="Trajectory range" />
          </>
        }
      />

      {summary.Holdings.length === 0 && data.accounts.length === 0 ? (
        <Panel className="overview-empty">
          <EmptyState
            icon="portfolio"
            title="Your book is empty"
            body="Load the demo desk or add an account to unlock risk analytics, allocation and the quant scanner."
            action={
              <button type="button" className="button primary" onClick={() => setView('portfolio')}>
                <Icon name="plus" size={15} /> Add an account
              </button>
            }
          />
        </Panel>
      ) : (
        <>
          <div className="hero-strip">
            <div className="hero-networth">
              <span className="eyebrow">TOTAL NET WORTH</span>
              <div className="hero-value">{money(summary.TotalNetWorth, { currency })}</div>
              <div className="hero-deltas">
                <span className={`hero-delta tone-${tone(summary.DayChangeBase)}`}>
                  <Delta value={num(summary.DayChangeBase)} moneyValue currency={currency} />
                  <small>today</small>
                </span>
                <span className={`hero-delta tone-${tone(summary.DayChangePct)}`}>
                  <Delta value={num(summary.DayChangePct)} />
                  <small>day %</small>
                </span>
                <span className="hero-meta">
                  {summary.Holdings.length} positions · {data.accounts.length} accounts
                </span>
              </div>
            </div>

            <div className="hero-kpis">
              <Kpi
                label="Cash"
                value={money(summary.TotalCash, { currency })}
                sub={`${pct(summary.CashPct, false)} of book`}
                icon="portfolio"
              />
              <Kpi
                label="Invested"
                value={money(summary.TotalInvested, { currency })}
                sub={`${pct(summary.InvestedPct, false)} deployed`}
                icon="activity"
              />
              <Kpi
                label="Unrealized P&L"
                value={money(summary.TotalUnrealPL, { currency, signed: true })}
                sub={summary.TotalUnrealPLPct !== null ? pct(summary.TotalUnrealPLPct) : '—'}
                tone={tone(summary.TotalUnrealPL)}
                icon="bolt"
              />
              <Kpi
                label="95% 1D VaR"
                value={money(risk.var_95_daily_base, { currency, compact: true })}
                sub={`${pct(-risk.var_95_daily_pct)} tail risk`}
                tone="neg"
                icon="shield"
                hint="Historical 95% daily Value at Risk"
              />
              <Kpi
                label="Beta vs SPY"
                value={risk.has_benchmark ? risk.beta_spy.toFixed(2) : '—'}
                sub={risk.has_benchmark ? `corr ${risk.corr_spy.toFixed(2)}` : 'awaiting benchmark'}
                icon="activity"
              />
              <Kpi
                label="Risk regime"
                value={<span className="kpi-badge-line">{risk.risk_regime || 'NO DATA'}</span>}
                sub={`${risk.sample_days} sample days`}
                tone={risk.risk_regime.includes('AGGRESSIVE') ? 'neg' : risk.risk_regime.includes('BALANCED') ? 'pos' : 'flat'}
                icon="shield"
              />
            </div>
          </div>

          <div className="overview-main">
            <Panel
              title="Net worth trajectory"
              code="TRAJ"
              subtitle={history.Points.length ? `${history.Points.length} points · interpolated where snapshots were missing` : undefined}
              className="trajectory-panel"
              actions={
                <div className="panel-action-stack">
                  <span className={`delta tone-${tone(history.ChangePct)}`}>
                    {money(history.ChangeBase, { currency, signed: true })} · {pct(history.ChangePct)}
                  </span>
                  <span className="muted small">{history.Range} window</span>
                </div>
              }
            >
              <LineChart
                labels={chart.labels}
                series={[
                  {
                    key: 'networth',
                    label: 'Net worth',
                    color: 'var(--accent)',
                    values: chart.values,
                    area: true,
                  },
                ]}
                height={286}
                formatValue={(value) => money(value, { currency, compact: true, decimals: 0 })}
                formatAxis={(value) => money(value, { currency, compact: true, decimals: 0 })}
                emptyLabel="Waiting for portfolio snapshots…"
              />
              <div className="chart-foot">
                <span><span className="legend-dot" style={{ background: 'var(--accent)' }} /> Net worth</span>
                <span className="muted">
                  {history.FirstSnapshotDate ? `First snapshot ${history.FirstSnapshotDate}` : 'Estimated from holdings & history'}
                </span>
              </div>
            </Panel>

            <Panel
              title="Institutional risk"
              code="RISK"
              className="risk-panel"
              actions={
                <>
                  <Badge tone={risk.risk_regime.includes('AGGRESSIVE') ? 'neg' : risk.risk_regime.includes('BALANCED') ? 'pos' : 'warn'}>
                    {risk.risk_regime || 'NO DATA'}
                  </Badge>
                  <button type="button" className="text-button" onClick={() => setView('risk')}>
                    Risk cockpit <Icon name="chevron-right" size={13} />
                  </button>
                </>
              }
            >
              <div className="risk-grid">
                <div className="risk-stat"><span>Annual vol</span><b>{pct(risk.annual_vol_pct, false)}</b></div>
                <div className="risk-stat"><span>Sharpe</span><b className={`tone-${tone(risk.sharpe_ratio)}`}>{risk.sharpe_ratio.toFixed(2)}</b></div>
                <div className="risk-stat"><span>Sortino</span><b className={`tone-${tone(risk.sortino_ratio)}`}>{risk.sortino_ratio.toFixed(2)}</b></div>
                <div className="risk-stat"><span>Max DD 1Y</span><b className="tone-neg">{pct(risk.max_drawdown_1y_pct)}</b></div>
                <div className="risk-stat"><span>CVaR 95%</span><b className="tone-neg">{money(risk.cvar_95_daily_base, { currency, compact: true })}</b><small>{pct(-risk.cvar_95_daily_pct)} expected shortfall</small></div>
                <div className="risk-stat"><span>Top holding</span><b>{risk.top_holding_symbol || '—'}</b><small>{pct(risk.top_holding_pct, false)} of book</small></div>
              </div>

              <div className="risk-gauges">
                <Gauge
                  value={risk.top3_concentration_pct}
                  label="Top-3 concentration"
                  lowLabel="diversified"
                  highLabel="concentrated"
                  bands={[25, 55]}
                />
                <Gauge
                  value={Math.min(100, (risk.effective_positions / 10) * 100)}
                  label={`Effective positions · ${risk.effective_positions.toFixed(1)}`}
                  lowLabel="few"
                  highLabel="many"
                  bands={[30, 65]}
                />
                <Gauge
                  value={risk.avg_pairwise_corr * 100}
                  label="Avg pairwise correlation"
                  lowLabel="independent"
                  highLabel="correlated"
                  bands={[35, 70]}
                />
              </div>

              <div className="risk-foot">
                <span><Icon name="shield" size={13} /> VaR / CVaR are historical, 252-day lookback</span>
                <span className="muted">{currency} book · global risk</span>
              </div>
            </Panel>
          </div>

          <div className="overview-lower">
            <Panel title="Allocation" code="ALLOC" subtitle="Cash + top positions" className="allocation-panel">
              <AllocationBar items={allocation} height={12} />
              <div className="alloc-legend">
                {allocation.map((item, index) => (
                  <button
                    key={`${item.label}-${index}`}
                    type="button"
                    className="alloc-legend-item"
                    onClick={() => item.label !== 'Cash' && item.label !== 'Other' && openSymbol(item.label)}
                  >
                    <span className="legend-dot" style={{ background: item.color }} />
                    <span className="alloc-name">{item.label}</span>
                    <span className="alloc-pct">
                      {pct((item.value / Math.max(1, num(summary.TotalNetWorth))) * 100, false)}
                    </span>
                    <span className="alloc-value">{money(item.value, { currency, compact: true })}</span>
                  </button>
                ))}
              </div>
            </Panel>

            <Panel
              title="Accounts"
              code="ACCT"
              actions={
                <button type="button" className="text-button" onClick={() => setView('portfolio')}>
                  Manage <Icon name="chevron-right" size={13} />
                </button>
              }
              className="accounts-panel"
              flush
            >
              <div className="table-wrap">
                <table className="data-table compact">
                  <thead>
                    <tr>
                      <th>Account</th>
                      <th className="num">Cash</th>
                      <th className="num">Invested</th>
                      <th className="num">Day</th>
                      <th className="num">Weight</th>
                    </tr>
                  </thead>
                  <tbody>
                    {summary.Accounts.map((valuation) => (
                      <tr key={valuation.Account.ID}>
                        <td>
                          <span className="cell-symbol">{valuation.Account.Name}</span>
                          <span className="cell-sub">{valuation.Account.Type} · {valuation.Account.Currency}</span>
                        </td>
                        <td className="num">{money(valuation.CashBase, { currency, compact: true })}</td>
                        <td className="num">{money(valuation.InvestedBase, { currency, compact: true })}</td>
                        <td className={`num tone-${tone(valuation.DayChange)}`}>
                          {money(valuation.DayChange, { currency, signed: true, compact: true })}
                        </td>
                        <td className="num">{pct(valuation.WeightPct, false, 1)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </Panel>

            <Panel title="Top positions" code="POS" className="positions-panel" flush actions={<span className="muted small">click to open &lt;DES&gt;</span>}>
              <div className="position-list">
                {topHoldings.map((holding) => {
                  const watched = watchSet.has(holding.Symbol)
                  return (
                    <div key={`${holding.Symbol}-${holding.HoldingID}`} className="position-row">
                      <button type="button" className="position-main" onClick={() => openSymbol(holding.Symbol)}>
                        <span className="symbol-avatar">{holding.Symbol.slice(0, 2)}</span>
                        <span className="position-copy">
                          <span className="cell-symbol">{holding.Symbol}</span>
                          <span className="cell-sub">{shares(holding.Shares)} sh · {pct(holding.WeightNetWorth, false, 1)} wt</span>
                        </span>
                      </button>
                      <BlockSparkline blocks={data.holding_sparklines[holding.Symbol] ?? ''} tone={tone(holding.DayChangePct)} />
                      <span className="position-value">
                        <b>{money(holding.ValueBase, { currency, compact: true })}</b>
                        <small className={`tone-${tone(holding.DayChangePct)}`}>{pct(holding.DayChangePct)}</small>
                      </span>
                      <button
                        type="button"
                        className={`icon-button subtle ${watched ? 'starred' : ''}`}
                        onClick={() => void toggleWatch(holding.Symbol, holding.Name)}
                        aria-label={watched ? `Remove ${holding.Symbol} from watchlist` : `Add ${holding.Symbol} to watchlist`}
                      >
                        <Icon name={watched ? 'star-filled' : 'star'} size={14} />
                      </button>
                    </div>
                  )
                })}
              </div>
            </Panel>
          </div>

          <div className="overview-signals">
            <Panel
              title="Quant signal radar"
              code="SIG"
              subtitle="Active strategy applied across the screened universe"
              actions={<button type="button" className="text-button" onClick={() => setView('discover')}>Open screener <Icon name="chevron-right" size={13} /></button>}
              flush
            >
              <div className="signal-radar">
                {signals.map((row) => (
                  <button key={row.Symbol} type="button" className="signal-card" onClick={() => openSymbol(row.Symbol)}>
                    <div className="signal-card-head">
                      <span className="cell-symbol">{row.Symbol}</span>
                      <Badge tone={scoreTone(row.QuantScore)}>{row.Verdict}</Badge>
                    </div>
                    <div className="signal-card-score">
                      <ScoreBar value={row.QuantScore} tone={scoreTone(row.QuantScore)} />
                      <span className={`signal-tag tone-${tone(row.DayChangePct)}`}>{pct(row.DayChangePct)}</span>
                    </div>
                    <div className="signal-card-foot">
                      <span>{row.StrategySignal}</span>
                      <span className="muted">1M {pct(row.Return1MPct)}</span>
                    </div>
                  </button>
                ))}
              </div>
            </Panel>

            {mover && (
              <Panel title="Top mover today" code="MOVE" className="mover-panel">
                <button type="button" className="mover" onClick={() => openSymbol(mover.Symbol)}>
                  <div>
                    <span className="eyebrow">BEST IN BOOK</span>
                    <div className="mover-symbol">{mover.Symbol}</div>
                    <div className="muted small">{mover.Name}</div>
                  </div>
                  <div className="mover-right">
                    <b className={`tone-${tone(mover.DayChangePct)}`}>{pct(mover.DayChangePct)}</b>
                    <span className={`tone-${tone(mover.DayChangePct)}`}>{money(mover.DayChangeBase, { currency, signed: true })}</span>
                    <span className="muted small">on {money(mover.ValueBase, { currency, compact: true })}</span>
                  </div>
                </button>
                <div className="mover-foot">
                  <span className="muted small">Live quote · {data.last_sync_at ? new Date(data.last_sync_at).toLocaleString() : 'not synced'}</span>
                  <button type="button" className="text-button" onClick={() => openSymbol(mover.Symbol)}>
                    Open DES <Icon name="arrow-up-right" size={13} />
                  </button>
                </div>
              </Panel>
            )}
          </div>
        </>
      )}
    </div>
  )
}
