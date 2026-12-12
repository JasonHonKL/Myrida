import { useEffect, useState } from 'react'
import { useTerminal } from '../store'
import { prefetchView } from '../routes'
import { ADVANCED_WORKSPACES, ALL_WORKSPACES, ESSENTIAL_WORKSPACES, isAdvancedWorkspace, type WorkspaceNavItem } from '../navigation'
import { Icon } from './Icons'

export function SideRail() {
  const { view, setView, health, serverLabel, checkingConnection, mode, setMode } = useTerminal()
  const [moreOpen, setMoreOpen] = useState(() => isAdvancedWorkspace(view))

  // Keep the active advanced workspace visible and collapse the extra tools
  // again when the user returns to an essential workspace.
  useEffect(() => {
    setMoreOpen(isAdvancedWorkspace(view))
  }, [view, mode])

  const renderItem = (item: WorkspaceNavItem, shortcut?: number) => (
    <button
      key={item.key}
      type="button"
      className={`rail-item ${view === item.key ? 'active' : ''}`}
      onClick={() => setView(item.key)}
      onMouseEnter={() => prefetchView(item.key)}
      onFocus={() => prefetchView(item.key)}
      aria-current={view === item.key ? 'page' : undefined}
      title={`${item.label} — ${item.hint}`}
    >
      <span className="rail-code">{mode === 'pro' ? item.code : shortcut ? String(shortcut) : '·'}</span>
      <Icon name={item.icon} size={19} />
      <span className="rail-label">{item.label}</span>
    </button>
  )

  return (
    <nav className="siderail" aria-label="Workspaces">
      <div className="siderail-functions">
        <span className="siderail-caption">{mode === 'pro' ? 'FUNC' : 'WORKSPACE'}</span>
        {mode === 'pro' ? (
          ALL_WORKSPACES.map((item) => renderItem(item))
        ) : (
          <>
            {ESSENTIAL_WORKSPACES.map((item, index) => renderItem(item, index + 1))}

            <button
              type="button"
              className={`rail-item rail-more ${moreOpen ? 'open' : ''}`}
              onClick={() => setMoreOpen((current) => !current)}
              aria-expanded={moreOpen}
              title="Research and automation tools"
            >
              <span className="rail-code">{moreOpen ? '−' : '+'}</span>
              <Icon name="filter" size={18} />
              <span className="rail-label">{moreOpen ? 'Less' : 'More'}</span>
            </button>

            {moreOpen && (
              <>
                <div className="rail-divider">
                  <span>Research</span>
                  <button type="button" className="rail-upgrade" onClick={() => setMode('pro')} title="Show the full desk">
                    Full desk <Icon name="chevron-right" size={11} />
                  </button>
                </div>
                {ADVANCED_WORKSPACES.map((item) => renderItem(item))}
              </>
            )}
          </>
        )}
      </div>

      <div className="siderail-bottom">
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
