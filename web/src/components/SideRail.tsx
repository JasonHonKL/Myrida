import { useTerminal } from '../store'
import { prefetchView } from '../routes'
import type { ViewKey } from '../types'
import { Icon, type IconName } from './Icons'

const NAV: { key: ViewKey; label: string; code: string; icon: IconName }[] = [
  { key: 'overview', label: 'Overview', code: 'F1', icon: 'overview' },
  { key: 'portfolio', label: 'Portfolio', code: 'F2', icon: 'portfolio' },
  { key: 'discover', label: 'Discover', code: 'F3', icon: 'discover' },
  { key: 'quant', label: 'Quant Lab', code: 'F4', icon: 'quant' },
  { key: 'quote', label: 'Quote DES', code: 'F5', icon: 'quote' },
  { key: 'news', label: 'News TOP', code: 'F6', icon: 'news' },
  { key: 'inbox', label: 'Desk Mail', code: 'F7', icon: 'inbox' },
  { key: 'agent', label: 'Desk Agent', code: 'F8', icon: 'bolt' },
  { key: 'risk', label: 'Risk', code: 'F9', icon: 'shield' },
  { key: 'monitor', label: 'Monitor', code: 'F10', icon: 'monitor' },
]

export function SideRail() {
  const { view, setView, health, serverLabel, checkingConnection } = useTerminal()

  return (
    <nav className="siderail" aria-label="Workspaces">
      <div className="siderail-functions">
        <span className="siderail-caption">FUNC</span>
        {NAV.map((item) => (
          <button
            key={item.key}
            type="button"
            className={`rail-item ${view === item.key ? 'active' : ''}`}
            onClick={() => setView(item.key)}
            onMouseEnter={() => prefetchView(item.key)}
            onFocus={() => prefetchView(item.key)}
            aria-current={view === item.key ? 'page' : undefined}
            title={`${item.label} (${item.code})`}
          >
            <span className="rail-code">{item.code}</span>
            <Icon name={item.icon} size={19} />
            <span className="rail-label">{item.label}</span>
          </button>
        ))}
      </div>

      <div className="siderail-bottom">
        <button
          type="button"
          className="rail-item rail-item-compact"
          onClick={() => setView('news')}
          onMouseEnter={() => prefetchView('news')}
          onFocus={() => prefetchView('news')}
          title="Live news wire"
        >
          <Icon name="activity" size={17} />
          <span className="rail-label">WIRE</span>
        </button>
        <div className={`rail-server ${health ? 'online' : 'offline'}`} title={serverLabel}>
          <span className={`live-dot ${health ? '' : 'down'}`} />
          <span className="rail-server-copy">
            <b>{health ? 'ONLINE' : checkingConnection ? 'CONNECT' : 'OFFLINE'}</b>
            <small>{serverLabel || 'local'}</small>
          </span>
        </div>
      </div>
    </nav>
  )
}
