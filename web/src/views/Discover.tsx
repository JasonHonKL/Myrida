import { useDeferredValue, useMemo, useState } from 'react'
import { useTerminal } from '../store'
import { Badge, BlockSparkline, EmptyState, Panel, ScoreBar, ViewHeader } from '../components/ui'
import { Icon } from '../components/Icons'
import { money, num, pct, scoreTone, signalTone, tone, trendTone } from '../format'

const CATEGORIES = ['All', 'Watchlist ★', 'Core ETFs', 'AI & Semis', 'Mega Cap', 'Macro & Rates', 'Finance & Health']

const SORTS = [
  { value: 'Quant Score', label: 'Quant score' },
  { value: 'Strategy Signal', label: 'Strategy signal' },
  { value: '1M Momentum', label: '1M momentum' },
  { value: '1Y Sharpe', label: '1Y Sharpe' },
  { value: 'RSI (Low→High)', label: 'RSI low → high' },
  { value: '1D Change', label: '1D change' },
]

export function Discover() {
  const { data, params, updateParams, openSymbol, openBacktest, toggleWatch } = useTerminal()
  const [query, setQuery] = useState('')
  const deferredQuery = useDeferredValue(query)
  if (!data) return null

  const watchSet = useMemo(() => new Set(Object.keys(data.watchlist)), [data.watchlist])

  const rows = useMemo(() => {
    const term = deferredQuery.trim().toLowerCase()
    return data.screener_rows.filter(
      (row) => !term || row.Symbol.toLowerCase().includes(term) || row.Name.toLowerCase().includes(term),
    )
  }, [data.screener_rows, deferredQuery])

  const stats = useMemo(() => {
    const loaded = data.screener_rows.filter((row) => row.HasData)
    const buys = loaded.filter((row) => row.SignalRank >= 2).length
    const avgScore = loaded.length ? loaded.reduce((sum, row) => sum + row.QuantScore, 0) / loaded.length : 0
    return { loaded: loaded.length, total: data.screener_rows.length, buys, avgScore }
  }, [data.screener_rows])

  const activeStrategy = data.strategies.find((strategy) => strategy.ID === data.active_strategy_id)

  return (
    <div className="view">
      <ViewHeader
        code="DISC"
        title="Quant screener"
        subtitle={`${stats.total} instruments · ${activeStrategy?.Name ?? 'default strategy'} · server-ranked`}
        live={
          <span className="view-live">
            <span className="live-dot" /> {data.refreshing ? 'WARMING OHLCV' : `${stats.loaded}/${stats.total} READY`}
          </span>
        }
        actions={
          <>
            {data.strategies.length > 0 && (
              <label className="select-control">
                <Icon name="quant" size={14} />
                <select
                  value={data.active_strategy_id}
                  onChange={(event) => updateParams({ strategyId: Number(event.target.value) })}
                  aria-label="Active strategy"
                >
                  {data.strategies.map((strategy) => (
                    <option key={strategy.ID} value={strategy.ID}>{strategy.Name}</option>
                  ))}
                </select>
              </label>
            )}
            <label className="select-control">
              <Icon name="filter" size={14} />
              <select
                value={params.discoverSort}
                onChange={(event) => updateParams({ discoverSort: event.target.value })}
                aria-label="Sort screener"
              >
                {SORTS.map((sort) => (
                  <option key={sort.value} value={sort.value}>{sort.label}</option>
                ))}
              </select>
            </label>
          </>
        }
      />

      <div className="screener-strip">
        <div className="screener-stat"><span>UNIVERSE</span><b>{stats.total}</b><small>curated + custom</small></div>
        <div className="screener-stat"><span>SCORED</span><b>{stats.loaded}</b><small>with OHLCV</small></div>
        <div className="screener-stat"><span>LONG SIGNALS</span><b className="tone-pos">{stats.buys}</b><small>entry or in trend</small></div>
        <div className="screener-stat"><span>AVG SCORE</span><b>{stats.avgScore.toFixed(0)}</b><small>0–100 composite</small></div>
        <div className="screener-stat"><span>WATCHLIST</span><b>{watchSet.size}</b><small>tracked names</small></div>
      </div>

      <div className="category-row" role="tablist" aria-label="Screener category">
        {CATEGORIES.map((category) => (
          <button
            key={category}
            type="button"
            role="tab"
            aria-selected={params.discoverCat === category}
            className={`category-chip ${params.discoverCat === category ? 'active' : ''}`}
            onClick={() => updateParams({ discoverCat: category })}
          >
            {category}
            {category === 'Watchlist ★' && <span className="chip-count">{watchSet.size}</span>}
          </button>
        ))}
        <label className="search-control screener-search">
          <Icon name="search" size={14} />
          <input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Filter the screen…" />
        </label>
      </div>

      <Panel
        title={params.discoverCat === 'All' ? 'Market scan' : params.discoverCat}
        code="SCAN"
        subtitle={`${rows.length} rows · sorted by ${params.discoverSort}`}
        flush
        actions={
          <span className="muted small">
            <Icon name="bolt" size={12} /> {data.refreshing ? 'Background OHLCV warm-up running' : 'Live quotes'}
          </span>
        }
      >
        {rows.length === 0 ? (
          <EmptyState
            icon="discover"
            title={params.discoverCat === 'Watchlist ★' ? 'Watchlist is empty' : query ? 'No matches' : 'No instruments in this category'}
            body={
              params.discoverCat === 'Watchlist ★'
                ? 'Star a ticker from the tape, portfolio or quote screen to pin it here.'
                : 'Try another category or clear the filter.'
            }
          />
        ) : (
          <div className="table-wrap">
            <table className="data-table screener-table">
              <thead>
                <tr>
                  <th className="rank-col">#</th>
                  <th>Symbol</th>
                  <th>Verdict</th>
                  <th className="num">Score</th>
                  <th>Signal</th>
                  <th className="num">Last</th>
                  <th className="num">1D</th>
                  <th className="num">1M</th>
                  <th className="num">RSI</th>
                  <th className="num">Sharpe</th>
                  <th>Trend</th>
                  <th>Spark</th>
                  <th className="actions-col" />
                </tr>
              </thead>
              <tbody>
                {rows.map((row, index) => {
                  const watched = watchSet.has(row.Symbol) || row.Watchlisted
                  return (
                    <tr key={row.Symbol} className={!row.HasData ? 'row-muted' : undefined}>
                      <td className="rank-col muted">{String(index + 1).padStart(2, '0')}</td>
                      <td>
                        <button type="button" className="cell-link" onClick={() => openSymbol(row.Symbol)}>
                          <span className="cell-symbol">{row.Symbol}</span>
                          <span className="cell-sub">{row.Name}</span>
                        </button>
                      </td>
                      <td><Badge tone={scoreTone(row.QuantScore)}>{row.Verdict}</Badge></td>
                      <td className="num"><ScoreBar value={row.QuantScore} tone={scoreTone(row.QuantScore)} /></td>
                      <td><span className={`signal-pill tone-${signalTone(row.SignalRank)}`}>{row.StrategySignal}</span></td>
                      <td className="num">{row.HasData ? money(row.Price, { currency: data.base_currency }) : '—'}</td>
                      <td className={`num tone-${tone(row.DayChangePct)}`}>{row.HasData ? pct(row.DayChangePct) : '—'}</td>
                      <td className={`num tone-${tone(row.Return1MPct)}`}>{row.HasData ? pct(row.Return1MPct) : '—'}</td>
                      <td className="num">
                        {row.HasRSI ? (
                          <span className={row.RSI14 >= 70 ? 'tone-neg' : row.RSI14 <= 33 ? 'tone-pos' : ''}>{row.RSI14.toFixed(1)}</span>
                        ) : '—'}
                      </td>
                      <td className={`num tone-${tone(row.Sharpe1Y)}`}>{row.HasData ? row.Sharpe1Y.toFixed(2) : '—'}</td>
                      <td><span className={`trend-pill tone-${trendTone(row.TrendLabel)}`}>{row.TrendLabel}</span></td>
                      <td><BlockSparkline blocks={row.Sparkline} tone={tone(row.DayChangePct)} /></td>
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
                            onClick={() => openBacktest(row.Symbol)}
                            title="Backtest this symbol"
                          >
                            <Icon name="quant" size={14} />
                          </button>
                          <button
                            type="button"
                            className="icon-button subtle"
                            onClick={() => openSymbol(row.Symbol)}
                            title="Open <DES>"
                          >
                            <Icon name="arrow-up-right" size={14} />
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

      <div className="discover-foot">
        <Panel title="How the score works" code="MODEL" className="discover-model">
          <div className="model-grid">
            <div><b>+22</b><span>Fresh strategy BUY trigger</span></div>
            <div><b>+14</b><span>Price &gt; SMA20 &gt; SMA50 trend</span></div>
            <div><b>+12</b><span>Risk-adjusted Sharpe ≥ 1.5</span></div>
            <div><b>+8</b><span>Oversold RSI mean-reversion setup</span></div>
            <div><b>−16</b><span>Exit rule triggered</span></div>
            <div><b>−12</b><span>Below both key moving averages</span></div>
          </div>
          <p className="model-note">
            Scores are clipped to 5–99 and blend technical factors with the active DSL strategy. A high score is a
            research starting point, not an order.
          </p>
        </Panel>
        <Panel title="Screener notes" code="NOTE" className="discover-note">
          <ul className="note-list">
            <li>Click a symbol to open the full <code>&lt;DES&gt;</code> deep-dive.</li>
            <li>Use <Icon name="quant" size={12} /> on a row to run the active strategy backtest.</li>
            <li>Newly discovered tickers warm their OHLCV in the background — scores appear automatically.</li>
            <li>Server sort is applied across the entire universe, not just the visible page.</li>
          </ul>
        </Panel>
      </div>
    </div>
  )
}
