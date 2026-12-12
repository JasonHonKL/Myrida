import { useEffect, useMemo, useRef, useState } from 'react'
import * as api from '../api'
import { CandleChart } from '../components/CandleChart'
import { Icon } from '../components/Icons'
import { Modal } from '../components/Modal'
import { SignedBar } from '../components/SignedBar'
import { OrderBlotter } from '../components/OrderBlotter'
import { Badge, BlockSparkline, EmptyState, Panel, Segmented, ViewHeader } from '../components/ui'
import { dateLabel, money, num, pct, relativeTime, tone } from '../format'
import { useLocalStorage } from '../hooks'
import { computeMarketInternals } from '../marketInternals'
import { useTerminal } from '../store'
import type { LivePosition, LiveSnapshot, NewsItem, PriceAlert, ServerMonitorLayout, TimeRange, ViewKey, WorkspaceParams, WorkspaceResponse } from '../types'

type PanelID = 'positions' | 'risk' | 'chart' | 'news' | 'alerts' | 'factor' | 'orders' | 'internals'
type Span = 4 | 6 | 8 | 12

interface PanelConfig {
  enabled: boolean
  span: Span
}

interface MonitorLayout {
  id?: number
  name: string
  panels: Record<PanelID, PanelConfig>
}

interface MonitorAlert {
  id: string
  severity: 'high' | 'medium' | 'low'
  title: string
  detail: string
  view: ViewKey
  symbol?: string
}

const PANEL_META: { id: PanelID; title: string; description: string }[] = [
  { id: 'positions', title: 'Positions / blotter', description: 'Live marks, day move, value and weight' },
  { id: 'risk', title: 'Risk pulse', description: 'Ex-ante vol, VaR, beta, top contributors' },
  { id: 'chart', title: 'Price chart', description: 'Candlesticks for the active quote' },
  { id: 'alerts', title: 'Alerts', description: 'Risk breaches, movers, signal and feed alerts' },
  { id: 'news', title: 'News wire', description: 'Latest market headlines' },
  { id: 'factor', title: 'Factor P&L', description: 'Today’s return decomposed by factor beta' },
  { id: 'orders', title: 'Paper order blotter', description: 'Ticket, validation, fills, cancels and audit trail' },
  { id: 'internals', title: 'Market internals', description: 'Breadth, trend participation, RSI and dispersion' },
]

const DEFAULT_LAYOUT: MonitorLayout = {
  name: 'Default monitor',
  panels: {
    positions: { enabled: true, span: 6 },
    risk: { enabled: true, span: 6 },
    chart: { enabled: true, span: 8 },
    alerts: { enabled: true, span: 4 },
    news: { enabled: true, span: 6 },
    factor: { enabled: true, span: 6 },
    orders: { enabled: true, span: 12 },
    internals: { enabled: true, span: 12 },
  },
}

const BUILTIN_LAYOUTS: MonitorLayout[] = [
  DEFAULT_LAYOUT,
  {
    name: 'Risk focus',
    panels: {
      positions: { enabled: true, span: 6 },
      risk: { enabled: true, span: 6 },
      chart: { enabled: false, span: 6 },
      alerts: { enabled: true, span: 6 },
      news: { enabled: false, span: 6 },
      factor: { enabled: true, span: 6 },
      orders: { enabled: true, span: 12 },
      internals: { enabled: true, span: 12 },
    },
  },
  {
    name: 'News flow',
    panels: {
      positions: { enabled: true, span: 6 },
      risk: { enabled: false, span: 6 },
      chart: { enabled: true, span: 6 },
      alerts: { enabled: true, span: 6 },
      news: { enabled: true, span: 12 },
      factor: { enabled: false, span: 6 },
      orders: { enabled: true, span: 12 },
      internals: { enabled: false, span: 12 },
    },
  },
]

function normalizeLayout(input: MonitorLayout | undefined): MonitorLayout {
  const panels = { ...DEFAULT_LAYOUT.panels }
  if (input?.panels) {
    for (const meta of PANEL_META) {
      const candidate = input.panels[meta.id]
      if (!candidate) continue
      panels[meta.id] = {
        enabled: Boolean(candidate.enabled),
        span: ([4, 6, 8, 12] as Span[]).includes(candidate.span) ? candidate.span : DEFAULT_LAYOUT.panels[meta.id].span,
      }
    }
  }
  return { ...(input?.id ? { id: input.id } : {}), name: input?.name?.trim() || DEFAULT_LAYOUT.name, panels }
}

function layoutFromServer(record: ServerMonitorLayout): MonitorLayout {
  const panels = { ...DEFAULT_LAYOUT.panels }
  for (const meta of PANEL_META) {
    const candidate = record.config?.panels?.[meta.id]
    if (!candidate) continue
    panels[meta.id] = {
      enabled: Boolean(candidate.enabled),
      span: ([4, 6, 8, 12] as Span[]).includes(candidate.span as Span)
        ? (candidate.span as Span)
        : DEFAULT_LAYOUT.panels[meta.id].span,
    }
  }
  return { id: record.id, name: record.name, panels }
}

function buildAlerts(
  data: WorkspaceResponse,
  live: LiveSnapshot | null,
  news: NewsItem[],
  streamConnected: boolean,
): MonitorAlert[] {
  const alerts: MonitorAlert[] = []
  const risk = data.portfolio_risk
  const positions: LivePosition[] = live?.positions?.length
    ? live.positions
    : data.global_summary.Holdings.map((holding) => ({
        symbol: holding.Symbol,
        name: holding.Name,
        price: num(holding.LatestPrice),
        day_change_pct: num(holding.DayChangePct),
        value_base: num(holding.ValueBase),
        weight_pct: num(holding.WeightNetWorth),
        shares: num(holding.Shares),
      }))
  const movers = [...positions].sort((a, b) => Math.abs(b.day_change_pct) - Math.abs(a.day_change_pct))
  const fresh = data.screener_rows.filter((row) => row.SignalRank === 3)
  const lastSync = live?.last_sync_at ?? data.last_sync_at
  const stale = lastSync ? Date.now() - new Date(lastSync).getTime() > 10 * 60_000 : true

  // User-defined price alerts lead the panel: triggered levels are urgent and
  // armed levels show how close the tape is to the next trigger.
  const userAlerts = data.price_alerts ?? []
  for (const alert of userAlerts.filter((item) => item.status === 'TRIGGERED')) {
    const firedPrice = alert.triggered_price ?? alert.last_price
    alerts.push({
      id: `user-alert-${alert.id}`,
      severity: 'high',
      title: `${alert.symbol} alert triggered`,
      detail: `Crossed ${alert.condition.toLowerCase()} ${money(alert.target, { currency: data.base_currency })}${firedPrice ? ` at ${money(firedPrice, { currency: data.base_currency })}` : ''}${alert.note ? ` · ${alert.note}` : ''}`,
      view: 'quote',
      symbol: alert.symbol,
    })
  }
  const armedAlerts = userAlerts
    .filter((item) => item.status === 'ARMED')
    .map((alert) => {
      const last = num(alert.last_price)
      const target = num(alert.target)
      const distance = last > 0 && target > 0 ? Math.abs(((last - target) / target) * 100) : null
      return { alert, last, distance }
    })
    .sort((a, b) => (a.distance ?? Number.POSITIVE_INFINITY) - (b.distance ?? Number.POSITIVE_INFINITY))
    .slice(0, 2)
  for (const { alert, last, distance } of armedAlerts) {
    alerts.push({
      id: `user-alert-${alert.id}`,
      severity: 'low',
      title: `${alert.symbol} ${alert.condition.toLowerCase()} ${money(alert.target, { currency: data.base_currency })}`,
      detail: `${last > 0 ? `Last ${money(last, { currency: data.base_currency })}` : 'Awaiting quote'}${distance !== null ? ` · ${distance.toFixed(1)}% away` : ''}${alert.note ? ` · ${alert.note}` : ''}`,
      view: 'quote',
      symbol: alert.symbol,
    })
  }

  if (!streamConnected) {
    alerts.push({
      id: 'stream',
      severity: 'high',
      title: 'Live feed reconnecting',
      detail: 'The SSE tape is offline. The last cached quotes remain visible.',
      view: 'risk',
    })
  }
  if (risk.risk_regime.includes('AGGRESSIVE')) {
    alerts.push({
      id: 'regime',
      severity: 'high',
      title: `Risk regime: ${risk.risk_regime}`,
      detail: `Top-3 concentration ${pct(risk.top3_concentration_pct, false, 1)} · 95% VaR ${pct(-risk.var_95_daily_pct)}`,
      view: 'risk',
    })
  } else if (risk.top3_concentration_pct >= 45) {
    alerts.push({
      id: 'concentration',
      severity: 'medium',
      title: 'Top-3 concentration above 45%',
      detail: `${pct(risk.top3_concentration_pct, false, 1)} of net worth sits in the top three positions.`,
      view: 'risk',
    })
  }
  if (risk.var_95_daily_pct >= 2) {
    alerts.push({
      id: 'var',
      severity: 'high',
      title: 'Tail risk elevated',
      detail: `95% 1D VaR is ${pct(-risk.var_95_daily_pct)} (${money(risk.var_95_daily_base, { currency: data.base_currency, compact: true })}).`,
      view: 'risk',
    })
  }
  if (stale) {
    alerts.push({
      id: 'stale',
      severity: 'medium',
      title: 'Market data is stale',
      detail: lastSync ? `Last sync ${relativeTime(lastSync)}.` : 'No completed quote sync yet.',
      view: 'overview',
    })
  }
  if (movers[0] && Math.abs(movers[0].day_change_pct) >= 3) {
    alerts.push({
      id: `mover-${movers[0].symbol}`,
      severity: 'medium',
      title: `${movers[0].symbol} is the largest mover`,
      detail: `${pct(movers[0].day_change_pct)} today · ${money(movers[0].value_base, { currency: data.base_currency, compact: true })} position.`,
      view: 'portfolio',
    })
  }
  if (fresh.length > 0) {
    alerts.push({
      id: 'fresh-signals',
      severity: 'medium',
      title: `${fresh.length} fresh BUY signal${fresh.length === 1 ? '' : 's'}`,
      detail: fresh.slice(0, 4).map((row) => row.Symbol).join(' · '),
      view: 'discover',
    })
  }
  if (data.backtest && data.backtest.OutOfSampleSharpe < 0) {
    alerts.push({
      id: 'oos',
      severity: 'high',
      title: 'Strategy fails out of sample',
      detail: `${data.backtest.Strategy.Name} OOS Sharpe ${data.backtest.OutOfSampleSharpe.toFixed(2)} · ${pct(data.backtest.OutOfSampleRetPct)}.`,
      view: 'quant',
    })
  } else if (data.backtest && data.backtest.OutOfSampleSharpe < 0.5) {
    alerts.push({
      id: 'oos-weak',
      severity: 'low',
      title: 'Walk-forward edge is weak',
      detail: `${data.backtest.Strategy.Name} OOS Sharpe ${data.backtest.OutOfSampleSharpe.toFixed(2)}.`,
      view: 'quant',
    })
  }
  if (news.length >= 20) {
    alerts.push({
      id: 'wire',
      severity: 'low',
      title: `${news.length} headlines on the wire`,
      detail: 'The news tape is active; open the wire for the full ranked feed.',
      view: 'news',
    })
  }
  const rank = { high: 0, medium: 1, low: 2 }
  return alerts.sort((a, b) => rank[a.severity] - rank[b.severity]).slice(0, 7)
}

function severityTone(severity: MonitorAlert['severity']): 'neg' | 'warn' | 'flat' {
  if (severity === 'high') return 'neg'
  if (severity === 'medium') return 'warn'
  return 'flat'
}

export function Monitor() {
  const { data, news, live, streamConnected, openSymbol, setView, params, updateParams, notify } = useTerminal()
  if (!data) return null
  return (
    <MonitorBody
      data={data}
      news={news}
      live={live}
      streamConnected={streamConnected}
      openSymbol={openSymbol}
      setView={setView}
      params={params}
      updateParams={updateParams}
      notify={notify}
    />
  )
}

function MonitorBody({
  data,
  news,
  live,
  streamConnected,
  openSymbol,
  setView,
  params,
  updateParams,
  notify,
}: {
  data: WorkspaceResponse
  news: NewsItem[]
  live: LiveSnapshot | null
  streamConnected: boolean
  openSymbol: (symbol: string) => void
  setView: (view: ViewKey) => void
  params: WorkspaceParams
  updateParams: (patch: Partial<WorkspaceParams>) => void
  notify: (message: string, tone?: 'info' | 'success' | 'error') => void
}) {
  const [layout, setLayout] = useLocalStorage<MonitorLayout>('myrida.web.monitor.layout', DEFAULT_LAYOUT)
  const [serverLayouts, setServerLayouts] = useState<ServerMonitorLayout[]>([])
  const [layoutsLoading, setLayoutsLoading] = useState(true)
  const [configureOpen, setConfigureOpen] = useState(false)
  const [draft, setDraft] = useState<MonitorLayout>(DEFAULT_LAYOUT)
  const [draftName, setDraftName] = useState(DEFAULT_LAYOUT.name)
  const [savingLayout, setSavingLayout] = useState(false)
  const layoutNameRef = useRef(layout.name)
  layoutNameRef.current = layout.name

  const current = normalizeLayout(layout)
  const currentServer = current.id
    ? serverLayouts.find((item) => item.id === current.id)
    : serverLayouts.find((item) => item.name === current.name)
  const serverPresets = serverLayouts.map(layoutFromServer)
  const allLayouts = [
    ...serverPresets,
    ...BUILTIN_LAYOUTS.filter((preset) => !serverPresets.some((item) => item.name === preset.name)),
  ]
  if (!allLayouts.some((item) => item.name === current.name)) allLayouts.unshift(current)

  useEffect(() => {
    const controller = new AbortController()
    api
      .listMonitorLayouts(controller.signal)
      .then((records) => {
        setServerLayouts(records)
        setLayoutsLoading(false)
      })
      .catch((error: unknown) => {
        if (error instanceof DOMException && error.name === 'AbortError') return
        setLayoutsLoading(false)
        notify(error instanceof Error ? error.message : 'Saved layouts unavailable', 'error')
      })
    try {
      localStorage.removeItem('myrida.web.monitor.saved')
    } catch {
      /* ignore */
    }
    return () => controller.abort()
  }, [notify])

  useEffect(() => {
    const match = serverLayouts.find((item) => item.name === layoutNameRef.current)
    if (match) setLayout(layoutFromServer(match))
  }, [serverLayouts, setLayout])

  const summary = data.global_summary
  const analytics = data.risk_analytics
  const risk = data.portfolio_risk
  const currency = data.base_currency
  const detail = data.security_detail
  const positions: LivePosition[] = live?.positions?.length
    ? live.positions
    : summary.Holdings.map((holding) => ({
        symbol: holding.Symbol,
        name: holding.Name,
        price: num(holding.LatestPrice),
        day_change_pct: num(holding.DayChangePct),
        value_base: num(holding.ValueBase),
        weight_pct: num(holding.WeightNetWorth),
        shares: num(holding.Shares),
      }))
  const sortedPositions = [...positions].sort((a, b) => b.weight_pct - a.weight_pct).slice(0, 8)
  const alerts = useMemo(
    () => buildAlerts(data, live, news, streamConnected),
    [data, live, news, streamConnected],
  )
  const internals = useMemo(() => computeMarketInternals(data.screener_rows), [data.screener_rows])
  const factorPnL = analytics.factor_pnl
  const maxFactorPnL = Math.max(
    1,
    ...factorPnL.factors.map((factor) => Math.abs(factor.contribution_pct)),
    Math.abs(factorPnL.residual_pct),
  )

  const openConfigure = () => {
    setDraft(normalizeLayout(current))
    setDraftName(current.name)
    setConfigureOpen(true)
  }

  const applyLayout = async (name: string) => {
    const next = normalizeLayout({ ...draft, name })
    setSavingLayout(true)
    try {
      const record = await api.saveMonitorLayout(next.name, { panels: next.panels })
      const saved = layoutFromServer(record)
      setServerLayouts((previous) => [
        record,
        ...previous.filter((item) => item.id !== record.id && item.name !== record.name),
      ])
      setLayout(saved)
      setConfigureOpen(false)
      notify(`Monitor layout “${saved.name}” saved to server`, 'success')
    } catch (error) {
      notify(error instanceof Error ? error.message : 'Could not save monitor layout', 'error')
    } finally {
      setSavingLayout(false)
    }
  }

  const deleteLayout = async () => {
    if (!currentServer) return
    try {
      await api.deleteMonitorLayout(currentServer.id)
      setServerLayouts((previous) => previous.filter((item) => item.id !== currentServer.id))
      if (current.id === currentServer.id || current.name === currentServer.name) {
        setLayout(DEFAULT_LAYOUT)
      }
      setConfigureOpen(false)
      notify(`Monitor layout “${currentServer.name}” deleted`, 'info')
    } catch (error) {
      notify(error instanceof Error ? error.message : 'Could not delete monitor layout', 'error')
    }
  }

  const setDraftPanel = (id: PanelID, patch: Partial<PanelConfig>) => {
    setDraft((previous) => ({
      ...previous,
      panels: { ...previous.panels, [id]: { ...previous.panels[id], ...patch } },
    }))
  }

  const changePreset = (name: string) => {
    const next = allLayouts.find((item) => item.name === name)
    if (!next) return
    setLayout(next)
    notify(`Monitor layout “${name}” applied`, 'info')
  }

  const orderedPanels = PANEL_META.filter((meta) => current.panels[meta.id]?.enabled)
  const spanFor = (id: PanelID) => current.panels[id]?.span ?? 6

  return (
    <div className="view">
      <ViewHeader
        code="MON"
        title="Tiled monitor"
        subtitle={`${orderedPanels.length} live panels · ${streamConnected ? 'SSE streaming' : 'feed reconnecting'} · saved layouts`}
        live={
          <span className={`view-live ${streamConnected ? '' : 'stream-offline'}`}>
            <span className={`live-dot ${streamConnected ? '' : 'down'}`} />
            {streamConnected ? 'STREAM LIVE' : 'STREAM OFF'}
          </span>
        }
        actions={
          <>
            <label className="select-control">
              <Icon name="overview" size={14} />
              <select value={current.name} onChange={(event) => changePreset(event.target.value)} aria-label="Monitor layout" disabled={layoutsLoading}>
                {allLayouts.map((preset) => (
                  <option key={preset.name} value={preset.name}>{preset.name}</option>
                ))}
              </select>
            </label>
            {currentServer && (
              <button type="button" className="icon-button subtle danger" onClick={() => void deleteLayout()} title="Delete saved layout">
                <Icon name="trash" size={14} />
              </button>
            )}
            <button type="button" className="button" onClick={openConfigure}>
              <Icon name="filter" size={15} /> Configure
            </button>
            <a className="button" href={api.riskCsvUrl()} download>
              <Icon name="download" size={15} /> CSV
            </a>
          </>
        }
      />

      <div className="monitor-status">
        <div>
          <span>NET WORTH</span>
          <b>{money(live?.net_worth ?? summary.TotalNetWorth, { currency })}</b>
          <small>{live ? 'live marks' : 'last workspace'}</small>
        </div>
        <div>
          <span>DAY P&amp;L</span>
          <b className={`tone-${tone(live?.day_change_pct ?? num(summary.DayChangePct))}`}>
            {money(live?.day_change_base ?? summary.DayChangeBase, { currency, signed: true })}
          </b>
          <small>{pct(live?.day_change_pct ?? num(summary.DayChangePct))}</small>
        </div>
        <div>
          <span>95% VAR</span>
          <b className="tone-neg">{pct(-risk.var_95_daily_pct)}</b>
          <small>{money(risk.var_95_daily_base, { currency, compact: true })}</small>
        </div>
        <div>
          <span>BETA SPY</span>
          <b>{risk.has_benchmark ? risk.beta_spy.toFixed(2) : '—'}</b>
          <small>corr {risk.has_benchmark ? risk.corr_spy.toFixed(2) : '—'}</small>
        </div>
        <div>
          <span>TOP RISK</span>
          <b>{analytics.contributions[0]?.symbol ?? '—'}</b>
          <small>{analytics.contributions[0] ? pct(analytics.contributions[0].risk_contribution_pct, false, 1) : '—'}</small>
        </div>
        <div>
          <span>FEED</span>
          <b className={streamConnected ? 'tone-pos' : 'tone-neg'}>{streamConnected ? 'LIVE' : 'OFFLINE'}</b>
          <small>{live?.last_sync_at ? `sync ${relativeTime(live.last_sync_at)}` : 'no tick'}</small>
        </div>
      </div>

      <div className="monitor-grid">
        {current.panels.positions.enabled && (
          <div className="monitor-tile" style={{ gridColumn: `span ${spanFor('positions')}` }}>
            <Panel
              title="Positions / blotter"
              code="POS"
              subtitle={`${positions.length} live marks`}
              flush
              actions={<button type="button" className="text-button" onClick={() => setView('portfolio')}>Portfolio <Icon name="chevron-right" size={13} /></button>}
            >
              <div className="table-wrap">
                <table className="data-table compact monitor-table">
                  <thead>
                    <tr>
                      <th>Symbol</th>
                      <th className="num">Last</th>
                      <th className="num">Day</th>
                      <th className="num">Value</th>
                      <th className="num">Wt</th>
                      <th>Trend</th>
                    </tr>
                  </thead>
                  <tbody>
                    {sortedPositions.map((position) => (
                      <tr key={position.symbol} className="clickable-row" onClick={() => openSymbol(position.symbol)}>
                        <td><span className="cell-symbol">{position.symbol}</span></td>
                        <td className="num">{position.price > 0 ? money(position.price, { currency }) : '—'}</td>
                        <td className={`num tone-${tone(position.day_change_pct)}`}>{pct(position.day_change_pct)}</td>
                        <td className="num">{money(position.value_base, { currency, compact: true })}</td>
                        <td className="num">{pct(position.weight_pct, false, 1)}</td>
                        <td><BlockSparkline blocks={data.holding_sparklines[position.symbol] ?? ''} tone={tone(position.day_change_pct)} /></td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </Panel>
          </div>
        )}

        {current.panels.risk.enabled && (
          <div className="monitor-tile" style={{ gridColumn: `span ${spanFor('risk')}` }}>
            <Panel
              title="Risk pulse"
              code="RISK"
              subtitle={risk.risk_regime || 'Ex-ante risk'}
              actions={<button type="button" className="text-button" onClick={() => setView('risk')}>Cockpit <Icon name="chevron-right" size={13} /></button>}
            >
              <div className="monitor-risk-grid">
                <div><span>Ex-ante vol</span><b>{pct(analytics.ex_ante_vol_pct, false)}</b><small>{analytics.sample_days}d</small></div>
                <div><span>Tracking error</span><b>{pct(analytics.tracking_error_pct, false)}</b><small>vs SPY</small></div>
                <div><span>CVaR 95%</span><b className="tone-neg">{pct(-risk.cvar_95_daily_pct)}</b><small>{money(risk.cvar_95_daily_base, { currency, compact: true })}</small></div>
                <div><span>Effective N</span><b>{analytics.contributions.length ? (1 / analytics.contributions.reduce((sum, item) => sum + (Math.abs(item.risk_contribution_pct) / 100) ** 2, 0)).toFixed(1) : '—'}</b><small>risk HHI</small></div>
              </div>
              <div className="monitor-risk-contrib">
                {analytics.contributions.slice(0, 4).map((row) => (
                  <div key={row.symbol} className="monitor-risk-row">
                    <span className="cell-symbol">{row.symbol}</span>
                    <SignedBar value={row.risk_contribution_pct} max={Math.max(1, ...analytics.contributions.map((item) => Math.abs(item.risk_contribution_pct)))} />
                    <b>{pct(row.risk_contribution_pct, false, 1)}</b>
                  </div>
                ))}
              </div>
            </Panel>
          </div>
        )}

        {current.panels.chart.enabled && (
          <div className="monitor-tile" style={{ gridColumn: `span ${spanFor('chart')}` }}>
            <Panel
              title={detail?.symbol ? `Chart · ${detail.symbol}` : 'Price chart'}
              code="CHART"
              subtitle={detail ? `${detail.chart_bars.length} bars · last ${money(detail.price, { currency: detail.currency })}` : undefined}
              actions={
                <>
                  <Segmented
                    options={[
                      { value: '1M' as TimeRange, label: '1M' },
                      { value: '1Y' as TimeRange, label: '1Y' },
                      { value: '5Y' as TimeRange, label: '5Y' },
                    ]}
                    value={params.quoteRange}
                    onChange={(value) => updateParams({ quoteRange: value })}
                    size="sm"
                    ariaLabel="Monitor chart range"
                  />
                  <button type="button" className="text-button" onClick={() => detail && openSymbol(detail.symbol)}>DES <Icon name="arrow-up-right" size={13} /></button>
                </>
              }
            >
              {detail && detail.chart_bars.length > 0 ? (
                <CandleChart
                  bars={detail.chart_bars}
                  sma={detail.chart_sma_20}
                  height={258}
                  formatPrice={(value) => money(value, { currency: detail.currency, decimals: value >= 1000 ? 0 : 2 })}
                />
              ) : (
                <EmptyState icon="quote" title="Chart warming up" body="Select a symbol or refresh the workspace to load OHLCV history." />
              )}
            </Panel>
          </div>
        )}

        {current.panels.alerts.enabled && (
          <div className="monitor-tile" style={{ gridColumn: `span ${spanFor('alerts')}` }}>
            <Panel
              title="Alerts"
              code="ALERT"
              subtitle={`${alerts.filter((alert) => alert.severity === 'high').length} high · ${alerts.length} total`}
              flush
            >
              <div className="monitor-alert-list">
                {alerts.length === 0 ? (
                  <EmptyState icon="check" title="No active alerts" body="Risk, signal and feed checks are inside tolerance." />
                ) : (
                  alerts.map((alert) => (
                    <button key={alert.id} type="button" className="monitor-alert" onClick={() => (alert.symbol ? openSymbol(alert.symbol) : setView(alert.view))}>
                      <span className={`alert-dot tone-${severityTone(alert.severity)}`} />
                      <span className="monitor-alert-copy">
                        <b>{alert.title}</b>
                        <small>{alert.detail}</small>
                      </span>
                      <Icon name="chevron-right" size={13} />
                    </button>
                  ))
                )}
              </div>
            </Panel>
          </div>
        )}

        {current.panels.news.enabled && (
          <div className="monitor-tile" style={{ gridColumn: `span ${spanFor('news')}` }}>
            <Panel
              title="News wire"
              code="WIRE"
              subtitle={`${news.length} headlines`}
              flush
              actions={<button type="button" className="text-button" onClick={() => setView('news')}>Open wire <Icon name="chevron-right" size={13} /></button>}
            >
              <div className="monitor-news-list">
                {news.slice(0, 6).map((item) => (
                  <a key={item.id} className="monitor-news-row" href={item.link} target="_blank" rel="noreferrer">
                    <span className="monitor-news-meta">{item.source} · {relativeTime(item.published_at)}</span>
                    <span className="monitor-news-title">{item.title}</span>
                  </a>
                ))}
              </div>
            </Panel>
          </div>
        )}

        {current.panels.factor.enabled && (
          <div className="monitor-tile" style={{ gridColumn: `span ${spanFor('factor')}` }}>
            <Panel
              title="Factor P&L"
              code="P&L"
              subtitle={factorPnL.has_data ? `total ${pct(factorPnL.total_pnl_pct)} · residual ${pct(factorPnL.residual_pct)}` : 'Awaiting factor returns'}
              actions={<a className="text-button" href={api.riskCsvUrl()} download>CSV <Icon name="download" size={12} /></a>}
            >
              {factorPnL.has_data ? (
                <div className="monitor-factor">
                  {factorPnL.factors.map((factor) => (
                    <div key={factor.factor} className="monitor-factor-row">
                      <span className="factor-mini">{factor.factor}<small>β {factor.beta.toFixed(2)}</small></span>
                      <SignedBar value={factor.contribution_pct} max={maxFactorPnL} />
                      <span className={`monitor-factor-value tone-${tone(factor.contribution_pct)}`}>
                        {pct(factor.contribution_pct)}
                        <small>{money(factor.contribution_base, { currency, signed: true, compact: true })}</small>
                      </span>
                    </div>
                  ))}
                  <div className="monitor-factor-row residual">
                    <span className="factor-mini">Residual<small>idiosyncratic</small></span>
                    <SignedBar value={factorPnL.residual_pct} max={maxFactorPnL} />
                    <span className={`monitor-factor-value tone-${tone(factorPnL.residual_pct)}`}>
                      {pct(factorPnL.residual_pct)}
                      <small>{money(factorPnL.residual_base, { currency, signed: true, compact: true })}</small>
                    </span>
                  </div>
                  <div className="monitor-factor-foot">
                    <span>Total {pct(factorPnL.total_pnl_pct)}</span>
                    <span>Explained {pct(factorPnL.explained_pct)}</span>
                  </div>
                </div>
              ) : (
                <EmptyState icon="activity" title="No factor attribution" body="Quote data for factor ETFs is required for a same-day decomposition." />
              )}
            </Panel>
          </div>
        )}

        {current.panels.orders.enabled && (
          <div className="monitor-tile" style={{ gridColumn: `span ${spanFor('orders')}` }}>
            <Panel
              title="Paper order blotter"
              code="ORD"
              subtitle="Ticket · validation · fills/cancels · audit trail"
              actions={<span className="muted small">paper fills update local cash &amp; holdings</span>}
            >
              <OrderBlotter />
            </Panel>
          </div>
        )}

        {current.panels.internals.enabled && (
          <div className="monitor-tile" style={{ gridColumn: `span ${spanFor('internals')}` }}>
            <Panel title="Market internals" code="BRD" subtitle="Screener breadth · 252d context" className="monitor-internals-panel">
              <div className="monitor-internals">
                <div><span>Breadth</span><b><span className="tone-pos">{internals.advancers}</span> / <span className="tone-neg">{internals.decliners}</span></b><small>{internals.total ? pct((internals.advancers / internals.total) * 100, false) : '—'} advancing</small></div>
                <div><span>Above 20D</span><b>{internals.total ? pct((internals.above20 / internals.total) * 100, false) : '—'}</b><small>{internals.above20}/{internals.total}</small></div>
                <div><span>Above 50D</span><b>{internals.total ? pct((internals.above50 / internals.total) * 100, false) : '—'}</b><small>{internals.above50}/{internals.total}</small></div>
                <div><span>Avg RSI</span><b>{internals.avgRsi.toFixed(1)}</b><small>screener</small></div>
                <div><span>1D dispersion</span><b>{pct(internals.dispersion, false)}</b><small>cross-sectional σ</small></div>
                <div><span>Avg 1M</span><b className={`tone-${tone(internals.avg1m)}`}>{pct(internals.avg1m)}</b><small>{internals.total} names</small></div>
              </div>
            </Panel>
          </div>
        )}
      </div>

      <Modal
        open={configureOpen}
        onClose={() => setConfigureOpen(false)}
        title="CONFIGURE MONITOR"
        subtitle="Choose panels, spans and a saved layout name"
        size="lg"
        footer={
          <>
            <button
              type="button"
              className="button"
              onClick={() => {
                setDraft(normalizeLayout(DEFAULT_LAYOUT))
                setDraftName(DEFAULT_LAYOUT.name)
              }}
            >
              Reset
            </button>
            <button type="button" className="button" onClick={() => setConfigureOpen(false)}>Cancel</button>
            {currentServer && (
              <button type="button" className="button danger" onClick={() => void deleteLayout()}>
                <Icon name="trash" size={15} /> Delete
              </button>
            )}
            <button type="button" className="button primary" onClick={() => void applyLayout(draftName.trim() || 'My monitor')} disabled={savingLayout}>
              {savingLayout ? <Icon name="refresh" size={15} className="spin" /> : <Icon name="save" size={15} />} Apply &amp; save
            </button>
          </>
        }
      >
        <div className="form-grid">
          <label className="field">
            <span>Layout name</span>
            <input value={draftName} onChange={(event) => setDraftName(event.target.value)} placeholder="My monitor" />
          </label>
          <div className="monitor-config-list">
            {PANEL_META.map((meta) => {
              const config = draft.panels[meta.id]
              return (
                <div key={meta.id} className="monitor-config-row">
                  <label className="monitor-config-toggle">
                    <input
                      type="checkbox"
                      checked={config.enabled}
                      onChange={(event) => setDraftPanel(meta.id, { enabled: event.target.checked })}
                    />
                    <span>
                      <b>{meta.title}</b>
                      <small>{meta.description}</small>
                    </span>
                  </label>
                  <select
                    value={config.span}
                    onChange={(event) => setDraftPanel(meta.id, { span: Number(event.target.value) as Span })}
                    disabled={!config.enabled}
                    aria-label={`${meta.title} span`}
                  >
                    <option value={4}>4 cols</option>
                    <option value={6}>6 cols</option>
                    <option value={8}>8 cols</option>
                    <option value={12}>12 cols</option>
                  </select>
                </div>
              )
            })}
          </div>
        </div>
      </Modal>
    </div>
  )
}
