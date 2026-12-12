import { useNow } from '../hooks'
import { clock } from '../format'
import { workspaceLabel } from '../navigation'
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
  const { health, serverLabel, latencyMs, lastUpdated, data, syncing, view, mode, streamConnected, live } = useTerminal()
  const now = useNow(1000)
  const linked = health !== null
  const pro = mode === 'pro'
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
      <span className="statusbar-view">{pro ? VIEW_CODES[view] : workspaceLabel(view)}</span>
      {pro && <span>SRV {serverLabel}</span>}
      <span className={linked ? 'tone-pos' : 'tone-neg'}>{linked ? 'LINK OK' : 'LINK DOWN'}</span>
      {pro && <span className={streamConnected ? 'tone-pos' : 'tone-neg'}>STREAM {streamConnected ? 'LIVE' : 'OFF'}</span>}
      {pro && <span>WS {latencyMs === null ? '—' : `${latencyMs}ms`}</span>}
      <span>SYNC {live?.last_sync_at ? clock(new Date(live.last_sync_at)) : lastUpdated ? clock(lastUpdated) : '—'}</span>
      <span>{data?.refreshing || syncing ? 'SYNCING' : 'LIVE'}</span>
      <span>{data?.global_summary.Holdings.length ?? 0} POS</span>
      {pro && <span>ACCT {data?.scoped_summary.FilterName || 'ALL'}</span>}
      <span className="statusbar-spacer" />
      <span>{pro ? 'F1–F10 NAV' : '1–5 NAV'}</span>
      <span>/ GO</span>
      <span>R REFRESH</span>
      <span>⌘K COMMAND</span>
      {!pro && <span>? HELP</span>}
      <span>{utc} UTC</span>
    </footer>
  )
}
