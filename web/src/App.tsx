import { Component, Suspense, useEffect, useState, type ErrorInfo, type ReactNode } from 'react'
import { CommandPalette } from './components/CommandPalette'
import { ConnectionScreen } from './components/ConnectionScreen'
import { Icon } from './components/Icons'
import { Onboarding } from './components/Onboarding'
import { Shortcuts } from './components/Shortcuts'
import { SideRail } from './components/SideRail'
import { StatusBar } from './components/StatusBar'
import { TickerTape } from './components/TickerTape'
import { Toasts } from './components/Toasts'
import { TopBar } from './components/TopBar'
import { useTerminal } from './store'
import type { ViewKey } from './types'
import { Agent, Discover, Inbox, Monitor, News, Portfolio, QuantLab, Quote, Risk, prefetchView } from './routes'
import { Overview } from './views/Overview' 

const VIEW_ORDER: ViewKey[] = ['overview', 'portfolio', 'discover', 'quant', 'quote', 'news', 'inbox', 'agent', 'risk', 'monitor']

const VIEW_TITLES: Record<ViewKey, string> = {
  overview: 'Overview',
  portfolio: 'Portfolio',
  discover: 'Discover',
  quant: 'Quant Lab',
  quote: 'Quote DES',
  news: 'News TOP',
  inbox: 'Desk Mail',
  agent: 'Desk Agent',
  risk: 'Risk Cockpit',
  monitor: 'Tiled Monitor',
}

class WorkspaceBoundary extends Component<{ children: ReactNode; resetKey: string }, { error: Error | null }> {
  state = { error: null as Error | null }

  static getDerivedStateFromError(error: Error) {
    return { error }
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error('Workspace render failed', error, info)
  }

  componentDidUpdate(previous: { resetKey: string }) {
    if (previous.resetKey !== this.props.resetKey && this.state.error) {
      this.setState({ error: null })
    }
  }

  render() {
    if (this.state.error) {
      return (
        <div className="workspace-crash">
          <span className="empty-icon"><Icon name="alert" size={24} /></span>
          <h2>This workspace failed to render</h2>
          <p>{this.state.error.message}</p>
          <button type="button" className="button" onClick={() => this.setState({ error: null })}>
            Reload workspace
          </button>
        </div>
      )
    }
    return this.props.children
  }
}

function ViewFallback() {
  return (
    <div className="view-loading" aria-label="Loading workspace">
      <div className="skeleton-grid">
        <div className="skeleton-card wide" />
        <div className="skeleton-card" />
        <div className="skeleton-card" />
        <div className="skeleton-card wide tall" />
        <div className="skeleton-card tall" />
      </div>
    </div>
  )
}

function WorkspaceView({ view }: { view: ViewKey }) {
  switch (view) {
    case 'portfolio':
      return <Portfolio />
    case 'discover':
      return <Discover />
    case 'quant':
      return <QuantLab />
    case 'quote':
      return <Quote />
    case 'news':
      return <News />
    case 'inbox':
      return <Inbox />
    case 'agent':
      return <Agent />
    case 'risk':
      return <Risk />
    case 'monitor':
      return <Monitor />
    default:
      return <Overview />
  }
}

export default function App() {
  const {
    online,
    checkingConnection,
    data,
    loading,
    syncing,
    error,
    softError,
    view,
    setView,
    refreshAll,
    reload,
    retryConnection,
    serverLabel,
  } = useTerminal()
  const [paletteOpen, setPaletteOpen] = useState(false)
  const [helpOpen, setHelpOpen] = useState(false)

  useEffect(() => {
    document.title = `MYRIDA · ${VIEW_TITLES[view]}`
  }, [view])

  useEffect(() => {
    const handler = (event: KeyboardEvent) => {
      const target = event.target as HTMLElement | null
      const typing =
        target &&
        (target.tagName === 'INPUT' ||
          target.tagName === 'TEXTAREA' ||
          target.tagName === 'SELECT' ||
          target.isContentEditable)

      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault()
        setPaletteOpen((current) => !current)
        return
      }
      if (typing) return
      if (document.querySelector('.modal-backdrop, .palette-backdrop')) return
      if (event.metaKey || event.ctrlKey || event.altKey) return

      if (event.key === '/') {
        event.preventDefault()
        setPaletteOpen(true)
      } else if (event.key === '?') {
        event.preventDefault()
        setHelpOpen(true)
      } else if (event.key.toLowerCase() === 'r') {
        event.preventDefault()
        void refreshAll()
      } else if (/^[0-9]$/.test(event.key) || /^F(10|[1-9])$/.test(event.key)) {
        event.preventDefault()
        const slot = event.key === '0' || event.key === 'F10' ? 10 : event.key.startsWith('F') ? Number(event.key.slice(1)) : Number(event.key)
        const nextView = VIEW_ORDER[slot - 1]
        prefetchView(nextView)
        setView(nextView)
        ;(document.activeElement as HTMLElement | null)?.blur()
      }
    }
    window.addEventListener('keydown', handler)
    return () => window.removeEventListener('keydown', handler)
  }, [refreshAll, setView])

  if (!online) {
    return (
      <>
        <ConnectionScreen />
        <Toasts />
      </>
    )
  }

  if (!data && loading) {
    return (
      <>
        <div className="boot-shell">
          <div className="boot-shell-brand">
            <span className="brand-mark">M</span>
            <div>
              <strong>MYRIDA</strong>
              <small>WEB TERMINAL</small>
            </div>
          </div>
          <div className="boot-shell-status">
            <Icon name="refresh" size={18} className="spin" />
            <span>Linking workspaces · building risk engine · pulling market tape</span>
          </div>
          <div className="skeleton-grid">
            <div className="skeleton-card wide" />
            <div className="skeleton-card" />
            <div className="skeleton-card" />
            <div className="skeleton-card wide tall" />
            <div className="skeleton-card tall" />
          </div>
          <span className="boot-shell-server"><Icon name="server" size={13} /> {serverLabel}</span>
        </div>
        <Toasts />
      </>
    )
  }

  if (!data) {
    return (
      <>
        <div className="connection-screen">
          <div className="boot-panel">
            <div className="boot-brand">
              <span className="boot-mark">M</span>
              <div>
                <h1>MYRIDA <span>&lt;GO&gt;</span></h1>
                <p>Workspace link failed</p>
              </div>
            </div>
            <div className="boot-log">
              <div className={checkingConnection ? 'boot-pending' : 'boot-fail'}>
                <span className="boot-dot" /> {error || 'The daemon responded, but the workspace payload failed.'}
              </div>
            </div>
            <div className="boot-input-row">
              <button type="button" className="button primary" onClick={retryConnection}>
                <Icon name="refresh" size={15} /> Retry workspace
              </button>
            </div>
            <p className="boot-hint">
              If this persists, inspect the server log or restart <code>myrida-server</code>. The TUI and web client share
              the same database at <code>~/.config/myrida/myrida.db</code>.
            </p>
          </div>
        </div>
        <Toasts />
      </>
    )
  }

  return (
    <div className="terminal-shell">
      <button
        type="button"
        className="skip-link"
        onClick={() => document.getElementById('workspace')?.focus()}
      >
        Skip to workspace
      </button>
      <TopBar onOpenPalette={() => setPaletteOpen(true)} onOpenHelp={() => setHelpOpen(true)} />
      <TickerTape />
      {softError && (
        <div className="soft-banner">
          <Icon name="alert" size={14} />
          <span>Live sync interrupted — {softError}</span>
          <button type="button" className="text-button" onClick={reload}>Retry</button>
        </div>
      )}
      <div className="shell-body">
        <SideRail />
        <main id="workspace" className="workspace" aria-live="polite" aria-busy={syncing} tabIndex={-1}>
          <WorkspaceBoundary resetKey={view}>
            <Suspense fallback={<ViewFallback />}>
              <div className="view-swap" key={view}>
                <WorkspaceView view={view} />
              </div>
            </Suspense>
          </WorkspaceBoundary>
        </main>
      </div>
      <StatusBar />
      {syncing && <div className="sync-progress" />}
      <Toasts />
      <CommandPalette open={paletteOpen} onClose={() => setPaletteOpen(false)} />
      <Shortcuts open={helpOpen} onClose={() => setHelpOpen(false)} />
      <Onboarding />
    </div>
  )
}
