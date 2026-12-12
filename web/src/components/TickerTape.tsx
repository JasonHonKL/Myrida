import { useTerminal } from '../store'
import { arrow, pct, tone } from '../format'

export function TickerTape() {
  const { data, live, openSymbol } = useTerminal()
  const items = live?.market_tape?.length ? live.market_tape : data?.market_tape ?? []
  const doubled = [...items, ...items]

  return (
    <div className="ticker-tape" role="region" aria-label="Market pulse tape">
      <span className="tape-label">
        <span className="live-dot" />
        MARKET PULSE
      </span>
      <div className="tape-viewport">
        {items.length === 0 ? (
          <span className="tape-loading">Waiting for market tape…</span>
        ) : (
          <div className="tape-track" style={{ animationDuration: `${Math.max(26, items.length * 7)}s` }}>
            {doubled.map((item, index) => {
              const itemTone = tone(item.day_change_pct)
              return (
                <button
                  key={`${item.symbol}-${index}`}
                  type="button"
                  className="tape-item"
                  onClick={() => openSymbol(item.symbol)}
                  tabIndex={index >= items.length ? -1 : 0}
                  aria-hidden={index >= items.length}
                >
                  <span className="tape-symbol">{item.symbol}</span>
                  <span className="tape-label-text">{item.label}</span>
                  <span className="tape-price">{item.has_quote ? item.price.toFixed(2) : '—'}</span>
                  <span className={`tape-change tone-${itemTone}`}>
                    {item.has_quote ? `${arrow(item.day_change_pct)} ${pct(item.day_change_pct)}` : 'NO QUOTE'}
                  </span>
                </button>
              )
            })}
          </div>
        )}
      </div>
      <span className="tape-time">REALTIME</span>
    </div>
  )
}
