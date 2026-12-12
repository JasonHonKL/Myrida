import { useEffect, useMemo, useState, type FormEvent } from 'react'
import * as api from '../api'
import { useDebouncedValue } from '../hooks'
import { useTerminal } from '../store'
import type { TickerMatch } from '../types'
import { CandleChart } from '../components/CandleChart'
import { Gauge, LineChart, ReturnLadder } from '../components/charts'
import { Badge, EmptyState, Panel, Segmented } from '../components/ui'
import { Icon } from '../components/Icons'
import { AddHoldingDialog } from '../components/AddHoldingDialog'
import { AlertDialog } from '../components/AlertDialog'
import { mentionsTicker, money, num, pct, relativeTime, tone, trendTone, volume } from '../format'

const RANGES = [
  { value: '1W' as const, label: '1W' },
  { value: '1M' as const, label: '1M' },
  { value: '1Y' as const, label: '1Y' },
  { value: '5Y' as const, label: '5Y' },
]

export function Quote() {
  const { data, params, updateParams, openBacktest, toggleWatch, setView, news } = useTerminal()
  const [symbolInput, setSymbolInput] = useState(params.quoteSymbol)
  const [suggestions, setSuggestions] = useState<TickerMatch[]>([])
  const [showSuggestions, setShowSuggestions] = useState(false)
  const [chartStyle, setChartStyle] = useState<'candles' | 'line'>('candles')
  const [addOpen, setAddOpen] = useState(false)
  const [alertOpen, setAlertOpen] = useState(false)
  const debounced = useDebouncedValue(symbolInput, 220)

  useEffect(() => {
    setSymbolInput(params.quoteSymbol)
  }, [params.quoteSymbol])

  useEffect(() => {
    const term = debounced.trim()
    if (term.length < 1) {
      setSuggestions([])
      return
    }
    const controller = new AbortController()
    api.searchTickers(term, controller.signal).then(setSuggestions).catch(() => setSuggestions([]))
    return () => controller.abort()
  }, [debounced])

  if (!data) return null

  const detail = data.security_detail
  if (!detail) {
    return (
      <div className="view">
        <Panel>
          <EmptyState icon="quote" title="Security detail warming up" body="The server is loading OHLCV history for this symbol." />
        </Panel>
      </div>
    )
  }

  const currency = detail.currency || data.base_currency
  const watched = detail.watchlisted || Boolean(data.watchlist[detail.symbol])
  const symbolAlerts = (data.price_alerts ?? []).filter((alert) => alert.symbol === detail.symbol)
  const triggeredAlerts = symbolAlerts.filter((alert) => alert.status === 'TRIGGERED').length
  const ranges = useMemo(
    () => [
      { label: '5D', value: detail.ret_5d, available: true },
      { label: '1M', value: detail.ret_1m, available: true },
      { label: '3M', value: detail.ret_3m, available: detail.has_3m },
      { label: '6M', value: detail.ret_6m, available: detail.has_6m },
      { label: '1Y', value: detail.ret_1y, available: detail.has_1y },
    ],
    [detail],
  )

  const lineSeries = useMemo(() => {
    const closes = (detail.chart_bars ?? []).map((bar) => bar.Close)
    const sma = detail.chart_sma_20 ?? []
    return [
      { key: 'close', label: detail.symbol, color: 'var(--accent)', values: closes, area: true },
      ...(sma.some((value) => value > 0)
        ? [{ key: 'sma', label: 'SMA 20', color: 'var(--blue)', values: sma.map((value) => (value > 0 ? value : Number.NaN)), dashed: true }]
        : []),
    ]
  }, [detail])

  const relatedNews = useMemo(() => {
    return news
      .filter(
        (item) =>
          item.tickers?.includes(detail.symbol) ||
          mentionsTicker(item.title, detail.symbol) ||
          detail.name.toUpperCase().split(/\s+/).some((word) => word.length > 4 && item.title.toUpperCase().includes(word)),
      )
      .slice(0, 6)
  }, [news, detail])

  const runSymbol = (symbol: string) => {
    const clean = symbol.trim().toUpperCase()
    if (!clean) return
    setSymbolInput(clean)
    setShowSuggestions(false)
    updateParams({ quoteSymbol: clean })
  }

  const techRows: { label: string; value: string; tone: 'pos' | 'neg' | 'flat' | 'warn'; note: string }[] = [
    {
      label: 'SMA 20',
      value: detail.sma_20 > 0 ? `${detail.dist_sma_20_pct >= 0 ? '+' : ''}${detail.dist_sma_20_pct.toFixed(2)}%` : '—',
      tone: tone(detail.dist_sma_20_pct),
      note: detail.sma_20 > 0 ? `@ ${money(detail.sma_20, { currency })}` : 'no data',
    },
    {
      label: 'SMA 50',
      value: detail.has_sma_50 ? `${detail.dist_sma_50_pct >= 0 ? '+' : ''}${detail.dist_sma_50_pct.toFixed(2)}%` : '—',
      tone: tone(detail.dist_sma_50_pct),
      note: detail.has_sma_50 ? `@ ${money(detail.sma_50, { currency })}` : 'no data',
    },
    {
      label: 'SMA 200',
      value: detail.has_sma_200 ? `${detail.dist_sma_200_pct >= 0 ? '+' : ''}${detail.dist_sma_200_pct.toFixed(2)}%` : '—',
      tone: tone(detail.dist_sma_200_pct),
      note: detail.has_sma_200 ? `@ ${money(detail.sma_200, { currency })}` : 'no data',
    },
    {
      label: 'RSI 14',
      value: detail.has_rsi ? detail.rsi_14.toFixed(1) : '—',
      tone: !detail.has_rsi ? 'flat' : detail.rsi_14 > 70 ? 'neg' : detail.rsi_14 < 33 ? 'pos' : 'flat',
      note: !detail.has_rsi ? 'no data' : detail.rsi_14 > 70 ? 'overbought' : detail.rsi_14 < 33 ? 'oversold' : 'neutral',
    },
    {
      label: 'MACD hist',
      value: detail.has_macd ? detail.macd_hist.toFixed(3) : '—',
      tone: tone(detail.macd_hist),
      note: detail.has_macd ? `signal ${detail.macd_signal.toFixed(2)}` : 'no data',
    },
    {
      label: 'Bollinger %B',
      value: detail.has_bb ? `${detail.bb_percent_b.toFixed(1)}%` : '—',
      tone: !detail.has_bb ? 'flat' : detail.bb_percent_b > 100 ? 'neg' : detail.bb_percent_b < 0 ? 'pos' : 'flat',
      note: detail.has_bb ? `${detail.bb_lower.toFixed(1)} – ${detail.bb_upper.toFixed(1)}` : 'no data',
    },
    {
      label: 'ATR 14',
      value: detail.atr_14_pct > 0 ? `${detail.atr_14_pct.toFixed(2)}%` : '—',
      tone: detail.atr_14_pct > 4 ? 'warn' : 'flat',
      note: detail.atr_14 > 0 ? money(detail.atr_14, { currency }) : 'no data',
    },
    {
      label: 'Relative vol',
      value: detail.relative_vol > 0 ? `${detail.relative_vol.toFixed(2)}×` : '—',
      tone: detail.relative_vol > 1.6 ? 'warn' : 'flat',
      note: `20D avg ${volume(detail.avg_volume_20)}`,
    },
    {
      label: 'Ann. vol 1Y',
      value: detail.ann_vol_1y > 0 ? pct(detail.ann_vol_1y, false) : '—',
      tone: detail.ann_vol_1y > 45 ? 'neg' : 'flat',
      note: `20D ${pct(detail.ann_vol_20d, false)}`,
    },
    {
      label: 'Sharpe 1Y',
      value: detail.sharpe_1y.toFixed(2),
      tone: tone(detail.sharpe_1y),
      note: 'daily returns',
    },
    {
      label: 'Sortino 1Y',
      value: detail.sortino_1y.toFixed(2),
      tone: tone(detail.sortino_1y),
      note: 'downside dev',
    },
    {
      label: 'Max DD 1Y',
      value: pct(detail.max_dd_1y),
      tone: 'neg',
      note: 'peak to trough',
    },
  ]

  return (
    <div className="view">
      <header className="quote-head">
        <div className="quote-identity">
          <span className="view-code">DES</span>
          <div>
            <div className="quote-symbol-row">
              <h1>{detail.symbol}</h1>
              <Badge tone={trendTone(detail.trend_regime)}>{detail.trend_regime}</Badge>
              {detail.consensus_verdict && <Badge tone={detail.bullish_count > detail.total_strategies / 2 ? 'pos' : 'flat'}>{detail.consensus_verdict}</Badge>}
            </div>
            <p>{detail.name} · {currency} · {detail.has_data ? 'live quote' : 'awaiting quote'}</p>
          </div>
        </div>

        <div className="quote-price-block">
          <div className="quote-price">{detail.price > 0 ? money(detail.price, { currency }) : '—'}</div>
          <div className={`quote-change tone-${tone(detail.day_change_pct)}`}>
            {money(detail.day_change, { currency, signed: true })} · {pct(detail.day_change_pct)}
            <small>today</small>
          </div>
        </div>

        <div className="quote-actions">
          <form
            className="symbol-search search-control"
            onSubmit={(event: FormEvent) => {
              event.preventDefault()
              runSymbol(symbolInput)
            }}
          >
            <Icon name="search" size={15} />
            <input
              value={symbolInput}
              onChange={(event) => {
                setSymbolInput(event.target.value.toUpperCase())
                setShowSuggestions(true)
              }}
              onFocus={() => setShowSuggestions(true)}
              placeholder="Symbol"
              spellCheck={false}
              autoComplete="off"
              aria-label="Security symbol"
            />
            {showSuggestions && suggestions.length > 0 && (
              <div className="autocomplete">
                {(suggestions ?? []).slice(0, 6).map((result) => (
                  <button key={result.Symbol} type="button" className="autocomplete-item" onClick={() => runSymbol(result.Symbol)}>
                    <b>{result.Symbol}</b>
                    <span>{result.Name}</span>
                    <small>{result.Exchange || result.Category}</small>
                  </button>
                ))}
              </div>
            )}
            <button type="submit" className="button primary">Load</button>
          </form>
          <Segmented options={RANGES} value={params.quoteRange} onChange={(value) => updateParams({ quoteRange: value })} size="sm" ariaLabel="Chart range" />
          <button type="button" className={`button ${watched ? 'starred' : ''}`} onClick={() => void toggleWatch(detail.symbol, detail.name)}>
            <Icon name={watched ? 'star-filled' : 'star'} size={15} /> {watched ? 'Watched' : 'Watch'}
          </button>
          <button type="button" className={`button ${triggeredAlerts > 0 ? 'alert-triggered' : ''}`} onClick={() => setAlertOpen(true)}>
            <Icon name="alert" size={15} /> Alert{symbolAlerts.length > 0 ? ` ${symbolAlerts.length}` : ''}
          </button>
          <button type="button" className="button" onClick={() => setAddOpen(true)} disabled={data.accounts.length === 0}>
            <Icon name="plus" size={15} /> Position
          </button>
          <button type="button" className="button primary" onClick={() => openBacktest(detail.symbol)}>
            <Icon name="quant" size={15} /> Backtest
          </button>
        </div>
      </header>

      <div className="quote-strip">
        <div><span>OPEN</span><b>{money(detail.open, { currency })}</b></div>
        <div><span>HIGH</span><b>{money(detail.high, { currency })}</b></div>
        <div><span>LOW</span><b>{money(detail.low, { currency })}</b></div>
        <div><span>PREV CLOSE</span><b>{money(detail.prev_close, { currency })}</b></div>
        <div><span>VOLUME</span><b>{volume(detail.volume)}</b></div>
        <div><span>REL VOL</span><b className={detail.relative_vol > 1.5 ? 'tone-warn' : ''}>{detail.relative_vol > 0 ? `${detail.relative_vol.toFixed(2)}×` : '—'}</b></div>
        <div><span>52W RANGE</span><b>{money(detail.low_52w, { currency, compact: true })} – {money(detail.high_52w, { currency, compact: true })}</b></div>
      </div>

      <div className="quote-main-grid">
        <Panel
          title="Price action"
          code="GP"
          subtitle={`${detail.chart_bars.length} bars · SMA(20) overlay · ${params.quoteRange}`}
          actions={
            <Segmented
              options={[
                { value: 'candles', label: 'Candles' },
                { value: 'line', label: 'Area' },
              ]}
              value={chartStyle}
              onChange={setChartStyle}
              size="sm"
              ariaLabel="Chart style"
            />
          }
          className="quote-chart-panel"
        >
          {chartStyle === 'candles' ? (
            <CandleChart
              bars={detail.chart_bars}
              sma={detail.chart_sma_20}
              height={410}
              formatPrice={(value) => money(value, { currency, decimals: value >= 1000 ? 0 : 2 })}
            />
          ) : (
            <LineChart
              labels={(detail.chart_bars ?? []).map((bar) => bar.Date)}
              series={lineSeries}
              height={410}
              formatValue={(value) => money(value, { currency })}
              formatAxis={(value) => money(value, { currency, compact: true })}
              emptyLabel="Waiting for price history…"
            />
          )}
          <div className="chart-foot">
            <span><span className="legend-dot" style={{ background: 'var(--accent)' }} /> SMA 20</span>
            <span className="muted">Volume bars on the lower pane · hover for OHLC</span>
          </div>
        </Panel>

        <div className="quote-side">
          <Panel title="Range & momentum" code="RNG">
            <div className="range-gauge">
              <div className="range-labels">
                <span>{money(detail.low_52w, { currency, compact: true })}</span>
                <span className="muted">52-week percentile</span>
                <span>{money(detail.high_52w, { currency, compact: true })}</span>
              </div>
              <Gauge value={detail.pct_in_52w} label="Position in 52W range" lowLabel="low" highLabel="high" bands={[25, 75]} />
            </div>
            <ReturnLadder items={ranges} />
            <div className="momentum-foot">
              <span>EMA 12 <b>{money(detail.ema_12, { currency })}</b></span>
              <span>ATR <b>{pct(detail.atr_14_pct, false)}</b></span>
            </div>
          </Panel>

          <Panel title="Technical matrix" code="TECH" flush>
            <div className="tech-grid">
              {techRows.map((row) => (
                <div key={row.label} className={`tech-cell tone-${row.tone}`}>
                  <span>{row.label}</span>
                  <b>{row.value}</b>
                  <small>{row.note}</small>
                </div>
              ))}
            </div>
          </Panel>
        </div>
      </div>

      <div className="quote-lower-grid">
        <Panel
          title="Strategy consensus matrix"
          code="CONS"
          subtitle={`${detail.bullish_count}/${detail.total_strategies} strategies long · ${detail.consensus_verdict || 'no consensus'}`}
          flush
          actions={<span className="muted small">1Y walk-forward per strategy</span>}
        >
          {detail.strategy_matrix.length === 0 ? (
            <EmptyState icon="quant" title="No strategy results" body="Save a quant strategy to run the consensus matrix on this security." />
          ) : (
            <div className="table-wrap">
              <table className="data-table compact consensus-table">
                <thead>
                  <tr>
                    <th>Strategy</th>
                    <th>Live signal</th>
                    <th className="num">1Y return</th>
                    <th className="num">Sharpe</th>
                    <th className="num">Max DD</th>
                    <th className="num">Win rate</th>
                    <th className="num">Trades</th>
                  </tr>
                </thead>
                <tbody>
                  {(detail.strategy_matrix ?? []).map((row) => (
                    <tr
                      key={row.strategy_id}
                      className="clickable-row"
                      onClick={() => {
                        updateParams({ strategyId: row.strategy_id, btSymbol: detail.symbol })
                        setView('quant')
                      }}
                    >
                      <td><span className="cell-symbol">{row.strategy_name}</span></td>
                      <td>
                        <span className={`signal-pill tone-${row.signal_rank >= 2 ? 'pos' : row.signal_rank === 0 ? 'neg' : 'flat'}`}>
                          {row.live_signal}
                        </span>
                      </td>
                      <td className={`num tone-${tone(row.return_1y_pct)}`}>{pct(row.return_1y_pct)}</td>
                      <td className={`num tone-${tone(row.sharpe_1y)}`}>{row.sharpe_1y.toFixed(2)}</td>
                      <td className="num tone-neg">{pct(row.max_dd_pct)}</td>
                      <td className="num">{pct(row.win_rate_pct, false)}</td>
                      <td className="num">{row.trades}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Panel>

        <Panel
          title="Symbol wire"
          code="NEWS"
          subtitle="Headlines matching this security"
          actions={<button type="button" className="text-button" onClick={() => setView('news')}>All news <Icon name="chevron-right" size={13} /></button>}
          flush
        >
          {relatedNews.length === 0 ? (
            <EmptyState icon="news" title="No matching headlines" body="The wire has no stories tagged to this symbol yet." />
          ) : (
            <div className="wire-list">
              {relatedNews.map((item) => (
                <a key={item.id} className="wire-item" href={item.link} target="_blank" rel="noreferrer">
                  <span className="wire-time">{relativeTime(item.published_at)}</span>
                  <span className="wire-title">{item.title}</span>
                  <span className="wire-source">{item.source}</span>
                </a>
              ))}
            </div>
          )}
        </Panel>
      </div>

      <AddHoldingDialog
        open={addOpen}
        onClose={() => setAddOpen(false)}
        accounts={data.accounts}
        defaultAccountId={data.accounts[0]?.ID ?? 0}
        defaultSymbol={detail.symbol}
      />
      <AlertDialog
        open={alertOpen}
        onClose={() => setAlertOpen(false)}
        symbol={detail.symbol}
        currentPrice={detail.price}
        currency={currency}
      />
    </div>
  )
}
