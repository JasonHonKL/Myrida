import { Fragment, useMemo, useState } from 'react'
import { riskCsvUrl } from '../api'
import { Icon } from '../components/Icons'
import { SignedBar } from '../components/SignedBar'
import { Badge, EmptyState, Panel, ViewHeader } from '../components/ui'
import { dateLabel, money, pct, tone } from '../format'
import { computeMarketInternals } from '../marketInternals'
import { useTerminal } from '../store'
import type { RiskAnalytics, RiskContribution, WorkspaceResponse } from '../types'

const FACTOR_LABELS: Record<string, string> = {
  SPY: 'S&P 500',
  QQQ: 'Nasdaq 100',
  TLT: '20Y UST',
  GLD: 'Gold',
  IWM: 'Russell 2000',
}

type RiskSort = 'risk' | 'vol' | 'beta' | 'weight' | 'adv'

const EMPTY_RISK_ANALYTICS: RiskAnalytics = {
  has_data: false,
  sample_days: 0,
  ex_ante_vol_pct: 0,
  tracking_error_pct: 0,
  worst_day_pct: 0,
  worst_day_date: '',
  worst_day_base: 0,
  best_day_pct: 0,
  best_day_date: '',
  best_day_base: 0,
  factor_betas: {},
  factor_names: [],
  contributions: [],
  correlation_symbols: [],
  correlation_matrix: [],
  scenarios: [],
  worst_days: [],
  factor_pnl: {
    has_data: false,
    total_pnl_pct: 0,
    total_pnl_base: 0,
    explained_pct: 0,
    explained_base: 0,
    residual_pct: 0,
    residual_base: 0,
    factors: [],
  },
}

function FactorLabel({ factor }: { factor: string }) {
  return (
    <span className="factor-label">
      <b>{factor}</b>
      <small>{FACTOR_LABELS[factor] ?? factor}</small>
    </span>
  )
}

function heatColor(value: number): string {
  const alpha = Math.min(0.82, Math.abs(value) * 0.72)
  if (value >= 0) return `rgba(47, 220, 154, ${alpha})`
  return `rgba(255, 93, 108, ${alpha})`
}

function heatText(value: number): string {
  return value >= 0.55 ? '#06110c' : 'var(--text)'
}

function formatLiquidity(days: number): string {
  if (days <= 0) return '—'
  if (days < 0.01) return '<0.01d'
  if (days < 1) return `${days.toFixed(2)}d`
  if (days < 100) return `${days.toFixed(1)}d`
  return '>100d'
}

function sortValue(row: RiskContribution, key: RiskSort): number {
  switch (key) {
    case 'vol':
      return row.ann_vol_pct
    case 'beta':
      return row.beta_spy
    case 'weight':
      return row.weight_pct
    case 'adv':
      return row.days_to_liquidate
    default:
      return row.risk_contribution_pct
  }
}

export function Risk() {
  const { data, openSymbol, reload } = useTerminal()
  if (!data) return null
  return <RiskBody data={data} openSymbol={openSymbol} reload={reload} />
}

function RiskBody({
  data,
  openSymbol,
  reload,
}: {
  data: WorkspaceResponse
  openSymbol: (symbol: string) => void
  reload: () => void
}) {
  const [sortKey, setSortKey] = useState<RiskSort>('risk')
  const [sortDir, setSortDir] = useState<'asc' | 'desc'>('desc')
  const analytics = data.risk_analytics ?? EMPTY_RISK_ANALYTICS
  const risk = data.portfolio_risk
  const summary = data.global_summary
  const currency = summary.BaseCurrency || data.base_currency

  const contributions = useMemo(() => {
    const rows = [...analytics.contributions]
    const direction = sortDir === 'asc' ? 1 : -1
    return rows.sort((a, b) => (sortValue(a, sortKey) - sortValue(b, sortKey)) * direction)
  }, [analytics.contributions, sortKey, sortDir])

  const riskBudget = useMemo(() => {
    const abs = analytics.contributions.map((item) => Math.abs(item.risk_contribution_pct))
    const total = abs.reduce((sum, value) => sum + value, 0)
    if (total <= 0) return { effective: 0, top3: 0, total: 0 }
    const fractions = abs.map((value) => value / total)
    const effective = 1 / fractions.reduce((sum, value) => sum + value * value, 0)
    const top3 = [...abs].sort((a, b) => b - a).slice(0, 3).reduce((sum, value) => sum + value, 0) / total * 100
    return { effective, top3, total }
  }, [analytics.contributions])

  if (!analytics.has_data) {
    return (
      <div className="view">
        <ViewHeader code="RSK" title="Risk cockpit" subtitle="Attribution · factor exposure · stress" />
        <Panel>
          <EmptyState
            icon="shield"
            title="Risk analytics warming up"
            body="Add holdings with OHLCV history to unlock ex-ante risk attribution, factor betas, correlation and stress scenarios."
            action={<button type="button" className="button" onClick={reload}><Icon name="refresh" size={15} /> Recompute</button>}
          />
        </Panel>
      </div>
    )
  }

  const internals = useMemo(() => computeMarketInternals(data.screener_rows), [data.screener_rows])

  const topRisk = analytics.contributions.reduce<RiskContribution | null>(
    (best, item) => (!best || item.risk_contribution_pct > best.risk_contribution_pct ? item : best),
    null,
  )
  const maxRisk = Math.max(1, ...analytics.contributions.map((item) => Math.abs(item.risk_contribution_pct)))
  const maxScenario = Math.max(1, ...analytics.scenarios.map((item) => Math.abs(item.estimated_pnl_pct)))
  const maxFactor = Math.max(1, ...Object.values(analytics.factor_betas).map((value) => Math.abs(value)))
  const matrix = analytics.correlation_matrix
  const symbols = analytics.correlation_symbols

  const changeSort = (next: RiskSort) => {
    if (next === sortKey) setSortDir((current) => (current === 'asc' ? 'desc' : 'asc'))
    else {
      setSortKey(next)
      setSortDir('desc')
    }
  }

  return (
    <div className="view">
      <ViewHeader
        code="RSK"
        title="Risk cockpit"
        subtitle={`Ex-ante ${analytics.sample_days}d · ${analytics.correlation_symbols.length || 0} correlation nodes · linear factor stress`}
        live={
          <span className="view-live">
            <span className="live-dot" /> LIVE RISK · {analytics.sample_days}D
          </span>
        }
        actions={
          <>
            <Badge tone={risk.risk_regime.includes('AGGRESSIVE') ? 'neg' : risk.risk_regime.includes('BALANCED') ? 'pos' : 'warn'}>
              {risk.risk_regime || 'NO REGIME'}
            </Badge>
            <a className="button" href={riskCsvUrl()} download>
              <Icon name="download" size={15} /> CSV
            </a>
            <button type="button" className="button" onClick={reload}>
              <Icon name="refresh" size={15} /> Recompute
            </button>
          </>
        }
      />

      <div className="risk-strip">
        <div className="risk-strip-cell">
          <span>EX-ANTE VOL</span>
          <b>{pct(analytics.ex_ante_vol_pct, false)}</b>
          <small>{analytics.sample_days}d sample</small>
        </div>
        <div className="risk-strip-cell">
          <span>TRACKING ERROR</span>
          <b>{pct(analytics.tracking_error_pct, false)}</b>
          <small>vs SPY</small>
        </div>
        <div className="risk-strip-cell">
          <span>95% 1D VAR</span>
          <b className="tone-neg">{pct(-risk.var_95_daily_pct)}</b>
          <small>{money(risk.var_95_daily_base, { currency, compact: true })}</small>
        </div>
        <div className="risk-strip-cell">
          <span>95% CVAR</span>
          <b className="tone-neg">{pct(-risk.cvar_95_daily_pct)}</b>
          <small>{money(risk.cvar_95_daily_base, { currency, compact: true })}</small>
        </div>
        <div className="risk-strip-cell">
          <span>BETA SPY</span>
          <b>{risk.has_benchmark ? risk.beta_spy.toFixed(2) : '—'}</b>
          <small>corr {risk.has_benchmark ? risk.corr_spy.toFixed(2) : '—'}</small>
        </div>
        <div className="risk-strip-cell">
          <span>WORST DAY</span>
          <b className="tone-neg">{pct(analytics.worst_day_pct)}</b>
          <small>{dateLabel(analytics.worst_day_date)} · {money(analytics.worst_day_base, { currency, compact: true })}</small>
        </div>
        <div className="risk-strip-cell">
          <span>BEST DAY</span>
          <b className="tone-pos">{pct(analytics.best_day_pct)}</b>
          <small>{dateLabel(analytics.best_day_date)} · {money(analytics.best_day_base, { currency, compact: true })}</small>
        </div>
        <div className="risk-strip-cell">
          <span>RISK EFFECTIVE N</span>
          <b>{riskBudget.effective.toFixed(1)}</b>
          <small>top-3 risk {pct(riskBudget.top3, false)}</small>
        </div>
        <div className="risk-strip-cell">
          <span>TOP RISK</span>
          <b>{topRisk?.symbol ?? '—'}</b>
          <small>{topRisk ? pct(topRisk.risk_contribution_pct, false) : '—'} of vol</small>
        </div>
      </div>

      <div className="internals-strip" aria-label="Market internals">
        <span className="internals-label">
          <Icon name="activity" size={13} /> MARKET INTERNALS
        </span>
        <div className="internals-cell">
          <span>BREADTH</span>
          <b><span className="tone-pos">{internals.advancers}</span> / <span className="tone-neg">{internals.decliners}</span></b>
          <small>{internals.total ? pct((internals.advancers / internals.total) * 100, false) : '—'} advancing</small>
        </div>
        <div className="internals-cell">
          <span>ABOVE 20D</span>
          <b>{internals.total ? pct((internals.above20 / internals.total) * 100, false) : '—'}</b>
          <small>{internals.above20}/{internals.total} names</small>
        </div>
        <div className="internals-cell">
          <span>ABOVE 50D</span>
          <b>{internals.total ? pct((internals.above50 / internals.total) * 100, false) : '—'}</b>
          <small>{internals.above50}/{internals.total} names</small>
        </div>
        <div className="internals-cell">
          <span>AVG RSI</span>
          <b className={internals.avgRsi > 70 ? 'tone-neg' : internals.avgRsi < 35 ? 'tone-pos' : undefined}>{internals.avgRsi.toFixed(1)}</b>
          <small>screener composite</small>
        </div>
        <div className="internals-cell">
          <span>1D DISPERSION</span>
          <b>{pct(internals.dispersion, false)}</b>
          <small>cross-sectional σ</small>
        </div>
        <div className="internals-cell">
          <span>AVG 1M</span>
          <b className={`tone-${tone(internals.avg1m)}`}>{pct(internals.avg1m)}</b>
          <small>{internals.total} loaded names</small>
        </div>
      </div>

      <div className="risk-main-grid">
        <div className="risk-left">
        <Panel
          title="Risk attribution"
          code="ATTR"
          subtitle="Marginal contribution to ex-ante volatility · 252d covariance"
          flush
          actions={<span className="muted small">click symbol to open DES</span>}
          className="risk-attr-panel"
        >
          <div className="table-wrap">
            <table className="data-table risk-table">
              <thead>
                <tr>
                  <th>Position</th>
                  <th className="num sortable" onClick={() => changeSort('weight')}>Weight {sortKey === 'weight' && (sortDir === 'asc' ? '↑' : '↓')}</th>
                  <th className="num sortable" onClick={() => changeSort('vol')}>Vol {sortKey === 'vol' && (sortDir === 'asc' ? '↑' : '↓')}</th>
                  <th className="num sortable" onClick={() => changeSort('beta')}>Beta {sortKey === 'beta' && (sortDir === 'asc' ? '↑' : '↓')}</th>
                  <th className="num">Corr</th>
                  <th className="num sortable" onClick={() => changeSort('risk')}>Risk % {sortKey === 'risk' && (sortDir === 'asc' ? '↑' : '↓')}</th>
                  <th className="risk-bar-col">Risk budget</th>
                  <th className="num">Vol $</th>
                  <th className="num sortable" onClick={() => changeSort('adv')}>ADV days {sortKey === 'adv' && (sortDir === 'asc' ? '↑' : '↓')}</th>
                </tr>
              </thead>
              <tbody>
                {contributions.map((row) => (
                  <tr key={row.symbol} className="clickable-row" onClick={() => openSymbol(row.symbol)}>
                    <td>
                      <span className="cell-symbol">{row.symbol}</span>
                      <span className="cell-sub">{row.name}</span>
                    </td>
                    <td className="num">{pct(row.weight_pct, false, 1)}</td>
                    <td className="num">{pct(row.ann_vol_pct, false, 1)}</td>
                    <td className={`num tone-${tone(row.beta_spy - 1)}`}>{row.beta_spy.toFixed(2)}</td>
                    <td className="num">{row.corr_spy.toFixed(2)}</td>
                    <td className={`num tone-${tone(row.risk_contribution_pct)}`}>{pct(row.risk_contribution_pct, false, 1)}</td>
                    <td className="risk-bar-col">
                      <div className="risk-bar-wrap">
                        <SignedBar value={row.risk_contribution_pct} max={maxRisk} />
                      </div>
                    </td>
                    <td className="num">{money(row.risk_contribution_base, { currency, compact: true })}</td>
                    <td className="num">{formatLiquidity(row.days_to_liquidate)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="risk-table-foot">
            <span><Icon name="shield" size={13} /> Risk contributions sum to 100% of ex-ante portfolio volatility.</span>
            <span className="muted">Covariance: sample, common trading dates</span>
          </div>
        </Panel>

        <Panel title="Risk budget" code="BUDGET" className="risk-budget-panel">
          <div className="budget-grid">
            <div><span>Top risk</span><b>{topRisk?.symbol ?? '—'}</b><small>{topRisk ? pct(topRisk.risk_contribution_pct, false, 1) : '—'}</small></div>
            <div><span>Top-3 risk share</span><b>{pct(riskBudget.top3, false, 1)}</b><small>of absolute risk</small></div>
            <div><span>Risk effective N</span><b>{riskBudget.effective.toFixed(1)}</b><small>1 / HHI</small></div>
            <div><span>Cash cushion</span><b>{pct(summary.CashPct, false, 1)}</b><small>zero-vol sleeve</small></div>
          </div>
          <div className="budget-note">
            <span className="budget-label">INTERPRETATION</span>
            <p>
              Risk is more concentrated than capital: {topRisk?.symbol ?? 'the top position'} carries the largest share
              of ex-ante volatility, while cash reduces total volatility without contributing risk. Effective N is based on
              absolute risk contributions.
            </p>
          </div>
          <div className="risk-note">
            A risk budget is a diagnostic, not an optimizer. Use the attribution table to decide where adding or trimming
            capital changes portfolio volatility most.
          </div>
        </Panel>

        </div>

        <div className="risk-side">
          <Panel
            title="Factor exposure"
            code="FACTOR"
            subtitle="OLS beta to daily factor returns"
            className="factor-panel"
          >
            <div className="factor-list">
              {analytics.factor_names.map((factor) => {
                const beta = analytics.factor_betas[factor] ?? 0
                return (
                  <div key={factor} className="factor-row">
                    <FactorLabel factor={factor} />
                    <SignedBar value={beta} max={maxFactor} />
                    <b className={`factor-value tone-${tone(beta)}`}>{beta.toFixed(2)}</b>
                  </div>
                )
              })}
            </div>
            <p className="risk-note">
              Positive bars are long factor beta; gold and rates provide only partial diversification. Beta is a linear
              approximation over the same 252-day window.
            </p>
          </Panel>

          <Panel
            title="Stress scenarios"
            code="STRESS"
            subtitle="Linear factor shocks · approximate P&L"
            className="stress-panel"
          >
            <div className="scenario-list">
              {analytics.scenarios.map((scenario) => (
                <div key={scenario.name} className="scenario-row">
                  <div className="scenario-head">
                    <span>
                      <b>{scenario.name}</b>
                      <small>{scenario.description}</small>
                    </span>
                    <span className={`scenario-pnl tone-${tone(scenario.estimated_pnl_pct)}`}>
                      {money(scenario.estimated_pnl_base, { currency, signed: true, compact: true })}
                      <small>{pct(scenario.estimated_pnl_pct)}</small>
                    </span>
                  </div>
                  <div className="scenario-body">
                    <SignedBar value={scenario.estimated_pnl_pct} max={maxScenario} />
                    <span className="scenario-shocks">
                      {scenario.shocks.map((shock) => (
                        <span key={shock.factor} className={`shock-chip tone-${tone(shock.shock_pct)}`}>
                          {shock.factor} {pct(shock.shock_pct)}
                        </span>
                      ))}
                    </span>
                  </div>
                </div>
              ))}
            </div>
            <p className="risk-note">
              Factor-model approximation, not a full revaluation. TLT is used as the duration proxy; shocks ignore convexity,
              liquidity gaps and instrument-specific basis.
            </p>
          </Panel>
        </div>
      </div>

      <div className="risk-lower-grid">
        <Panel
          title="Correlation matrix"
          code="CORR"
          subtitle={`${analytics.sample_days}d pairwise daily returns`}
          className="corr-panel"
          actions={<span className="muted small">green positive · red negative</span>}
        >
          {matrix.length === 0 ? (
            <EmptyState icon="activity" title="Not enough history" body="Correlation needs overlapping OHLCV history for at least two positions." />
          ) : (
            <>
              <div className="corr-wrap">
                <div className="corr-grid" style={{ gridTemplateColumns: `64px repeat(${symbols.length}, minmax(34px, 1fr))` }}>
                  <span className="corr-corner" />
                  {symbols.map((symbol) => (
                    <button key={`col-${symbol}`} type="button" className="corr-head" onClick={() => openSymbol(symbol)}>
                      {symbol}
                    </button>
                  ))}
                  {symbols.map((rowSymbol, rowIndex) => (
                    <Fragment key={`row-${rowSymbol}`}>
                      <button type="button" className="corr-row-head" onClick={() => openSymbol(rowSymbol)}>
                        {rowSymbol}
                      </button>
                      {symbols.map((colSymbol, colIndex) => {
                        const value = matrix[rowIndex]?.[colIndex] ?? 0
                        return (
                          <span
                            key={`${rowSymbol}-${colSymbol}`}
                            className="corr-cell"
                            style={{
                              background: rowIndex === colIndex ? 'var(--accent-soft)' : heatColor(value),
                              color: rowIndex === colIndex ? 'var(--accent)' : heatText(value),
                            }}
                            title={`${rowSymbol} / ${colSymbol} · ${value.toFixed(3)}`}
                          >
                            {value.toFixed(2)}
                          </span>
                        )
                      })}
                    </Fragment>
                  ))}
                </div>
              </div>
              <div className="corr-legend">
                <span>−1</span>
                <span className="corr-legend-ramp" />
                <span>+1</span>
              </div>
            </>
          )}
        </Panel>

        <Panel title="Tail sessions" code="TAIL" subtitle={`Worst 5 of ${analytics.sample_days} sessions`} flush className="tail-panel">
          <div className="table-wrap">
            <table className="data-table compact">
              <thead>
                <tr>
                  <th>Date</th>
                  <th className="num">Return</th>
                  <th className="num">P&amp;L</th>
                  <th>Profile</th>
                </tr>
              </thead>
              <tbody>
                {analytics.worst_days.map((day) => (
                  <tr key={day.date}>
                    <td>{dateLabel(day.date)}</td>
                    <td className={`num tone-${tone(day.return_pct)}`}>{pct(day.return_pct)}</td>
                    <td className={`num tone-${tone(day.pnl_base)}`}>{money(day.pnl_base, { currency, signed: true, compact: true })}</td>
                    <td className="tail-bar-cell"><SignedBar value={day.return_pct} max={Math.max(1, ...analytics.worst_days.map((item) => Math.abs(item.return_pct)))} /></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="risk-table-foot">
            <span>Historical worst sessions are descriptive, not a VaR model.</span>
            <span className="muted">Sample window: {analytics.sample_days}d</span>
          </div>
        </Panel>

      </div>
    </div>
  )
}
