import { useNow } from '../hooks'
import { clock, relativeTime } from '../format'
import { useTerminal } from '../store'
import { Icon } from './Icons'

const THEMES = [
  { value: 'amber', label: 'Bloomberg Amber' },
  { value: 'tokyo', label: 'Tokyo Night' },
  { value: 'matrix', label: 'Matrix Green' },
  { value: 'ice', label: 'Nordic Ice' },
  { value: 'rose', label: 'Rosé Pine' },
]

export function TopBar({
  onOpenPalette,
  onOpenHelp,
}: {
  onOpenPalette: () => void
  onOpenHelp: () => void
}) {
  const {
    health,
    syncing,
    lastUpdated,
    serverLabel,
    theme,
    setTheme,
    mode,
    setMode,
    refreshAll,
    checkingConnection,
  } = useTerminal()
  const now = useNow(1000)
  const utc = now.toLocaleTimeString('en-GB', {
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    timeZone: 'UTC',
    hour12: false,
  })

  return (
    <header className="topbar">
      <div className="topbar-brand">
        <span className="brand-mark">M</span>
        <span className="brand-copy">
          <strong>MYRIDA</strong>
          <small>WEB TERMINAL</small>
        </span>
      </div>

      <button type="button" className="omni-trigger" onClick={onOpenPalette}>
        <span className="omni-key">&lt;GO&gt;</span>
        <Icon name="search" size={15} />
        <span className="omni-placeholder">Search ticker, strategy, or command…</span>
        <kbd className="omni-kbd">⌘K</kbd>
      </button>

      <div className="topbar-status">
        <span
          className={`live-chip ${health ? 'live' : 'down'}`}
          title={health ? `Server ${health.status} · v${health.version} · ${health.db_path}` : 'Server unreachable'}
        >
          <span className="live-dot" />
          {health ? 'LIVE' : checkingConnection ? 'CONNECTING' : 'OFFLINE'}
        </span>
        <span className="sync-text">
          {syncing ? 'SYNCING…' : lastUpdated ? `SYNC ${clock(lastUpdated)}` : 'NO SYNC'}
        </span>
        <span className="topbar-clock" title={now.toLocaleString()}>
          <span>{clock(now)}</span>
          <small>{utc} UTC</small>
        </span>
      </div>

      <div className="topbar-actions">
        <div className="mode-switch" role="group" aria-label="Workspace mode">
          <button
            type="button"
            className={mode === 'simple' ? 'active' : ''}
            onClick={() => setMode('simple')}
            title="Essentials: five workspaces and a cleaner Overview"
          >
            Simple
          </button>
          <button
            type="button"
            className={mode === 'pro' ? 'active' : ''}
            onClick={() => setMode('pro')}
            title="Full desk: every workspace, function key and advanced panel"
          >
            Pro
          </button>
        </div>
        <label className="theme-select" title="Terminal theme">
          <Icon name="palette" size={15} />
          <select value={theme} onChange={(event) => setTheme(event.target.value)} aria-label="Theme">
            {THEMES.map((option) => (
              <option key={option.value} value={option.value}>
                {option.label}
              </option>
            ))}
          </select>
        </label>
        <button
          type="button"
          className="icon-button"
          onClick={() => void refreshAll()}
          title="Refresh market data"
          aria-label="Refresh market data"
        >
          <Icon name="refresh" size={16} className={syncing ? 'spin' : undefined} />
        </button>
        <button type="button" className="icon-button" onClick={onOpenHelp} title="Keyboard shortcuts" aria-label="Help">
          <Icon name="help" size={16} />
        </button>
        <span className="server-chip" title={serverLabel}>
          <Icon name="server" size={13} />
          <span>{serverLabel}</span>
        </span>
      </div>

      {mode === 'pro' && (
        <span className="topbar-sync-note" aria-hidden="true">
          {relativeTime(lastUpdated?.toISOString(), now.getTime())}
        </span>
      )}
    </header>
  )
}
