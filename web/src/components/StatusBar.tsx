import { useNow } from '../hooks'
import { clock } from '../format'
import { useTerminal } from '../store'
import type { ViewKey } from '../types'

const VIEW_CODES: Record<ViewKey, string> = {
  overview: 'OVW',
  portfolio: 'PORT',
  discover: 'DISC',
  quant: 'LAB',
  quote: 'DES',
  news: 'TOP',
  inbox: 'MSG',
  agent: 'AI',
  risk: 'RSK',
  monitor: 'MON',
}

export function StatusBar() {
  const { health, serverLabel, latencyMs, lastUpdated, data, syncing, view, streamConnected, live } = useTerminal()
  const now = useNow(1000)
  const linked = health !== null
  const utc = now.toLocaleTimeString('en-GB', {
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    timeZone: 'UTC',
    hour12: false,
  })
  return (
    <footer className="statusbar" aria-label="Terminal status">
      <span className="statusbar-brand">MYRIDA {health ? `v${health.version}` : '—'}</span>
      <span className="statusbar-view">{VIEW_CODES[view]}</span>
      <span>SRV {serverLabel}</span>
      <span className={linked ? 'tone-pos' : 'tone-neg'}>{linked ? 'LINK OK' : 'LINK DOWN'}</span>
      <span className={streamConnected ? 'tone-pos' : 'tone-neg'}>STREAM {streamConnected ? 'LIVE' : 'OFF'}</span>
      <span>WS {latencyMs === null ? '—' : `${latencyMs}ms`}</span>
      <span>SYNC {live?.last_sync_at ? clock(new Date(live.last_sync_at)) : lastUpdated ? clock(lastUpdated) : '—'}</span>
      <span>{data?.refreshing || syncing ? 'SYNCING' : 'LIVE'}</span>
      <span>{data?.global_summary.Holdings.length ?? 0} POS</span>
      <span>ACCT {data?.scoped_summary.FilterName || 'ALL'}</span>
      <span className="statusbar-spacer" />
      <span>F1–F9 NAV</span>
      <span>/ GO</span>
      <span>R REFRESH</span>
      <span>⌘K COMMAND</span>
      <span>{utc} UTC</span>
    </footer>
  )
}
