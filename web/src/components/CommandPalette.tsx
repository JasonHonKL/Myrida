import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react'
import * as api from '../api'
import { useDebouncedValue } from '../hooks'
import { useTerminal } from '../store'
import type { TickerMatch, ViewKey } from '../types'
import { Icon, type IconName } from './Icons'

interface PaletteEntry {
  id: string
  label: string
  hint: string
  icon: IconName
  group: string
  run: (modifier?: boolean) => void
}

export function CommandPalette({ open, onClose }: { open: boolean; onClose: () => void }) {
  const {
    data,
    setView,
    refreshAll,
    seedDemo,
    resetDemo,
    openSymbol,
    openBacktest,
    notify,
    setTheme,
  } = useTerminal()
  const [query, setQuery] = useState('')
  const debounced = useDebouncedValue(query, 180)
  const [tickers, setTickers] = useState<TickerMatch[]>([])
  const [searching, setSearching] = useState(false)
  const [active, setActive] = useState(0)
  const inputRef = useRef<HTMLInputElement>(null)
  const listRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    setQuery('')
    setActive(0)
    setTickers([])
    window.setTimeout(() => inputRef.current?.focus(), 30)
  }, [open])

  useEffect(() => {
    if (!open) return
    const term = debounced.trim()
    if (!term) {
      setTickers([])
      setSearching(false)
      return
    }
    const controller = new AbortController()
    setSearching(true)
    api
      .searchTickers(term, controller.signal)
      .then((results) => setTickers(results))
      .catch(() => setTickers([]))
      .finally(() => setSearching(false))
    return () => controller.abort()
  }, [debounced, open])

  const navigate = (view: ViewKey) => {
    setView(view)
    onClose()
  }

  const commandEntries = useMemo<PaletteEntry[]>(() => {
    const commands: PaletteEntry[] = [
      { id: 'nav-overview', label: 'Overview', hint: 'F1 · executive dashboard', icon: 'overview', group: 'Navigate', run: () => navigate('overview') },
      { id: 'nav-portfolio', label: 'Portfolio', hint: 'F2 · accounts & holdings', icon: 'portfolio', group: 'Navigate', run: () => navigate('portfolio') },
      { id: 'nav-discover', label: 'Discover screener', hint: 'F3 · quant factor scanner', icon: 'discover', group: 'Navigate', run: () => navigate('discover') },
      { id: 'nav-quant', label: 'Quant Lab', hint: 'F4 · strategies & backtests', icon: 'quant', group: 'Navigate', run: () => navigate('quant') },
      { id: 'nav-quote', label: 'Quote <DES>', hint: 'F5 · security deep-dive', icon: 'quote', group: 'Navigate', run: () => navigate('quote') },
      { id: 'nav-news', label: 'News wire / TOP', hint: 'F6 · live market headlines', icon: 'news', group: 'Navigate', run: () => navigate('news') },
      { id: 'nav-inbox', label: 'Desk Mail / MSG', hint: 'F7 · generated desk briefs', icon: 'inbox', group: 'Navigate', run: () => navigate('inbox') },
      { id: 'nav-agent', label: 'Desk Agent', hint: 'F8 · OpenCode research agent', icon: 'bolt', group: 'Navigate', run: () => navigate('agent') },
      { id: 'nav-risk', label: 'Risk cockpit', hint: 'F9 · attribution, factors, stress', icon: 'shield', group: 'Navigate', run: () => navigate('risk') },
      { id: 'nav-monitor', label: 'Tiled monitor', hint: 'F10 · saved layouts + live stream', icon: 'monitor', group: 'Navigate', run: () => navigate('monitor') },
      { id: 'act-refresh', label: 'Refresh market data', hint: 'Pull live quotes + OHLCV', icon: 'refresh', group: 'Actions', run: () => { void refreshAll(); onClose() } },
      { id: 'act-demo', label: 'Load demo desk', hint: 'Seed sample portfolio + history', icon: 'bolt', group: 'Actions', run: () => { void seedDemo().catch(() => undefined); onClose() } },
      { id: 'act-reset', label: 'Reset portfolio', hint: 'Clear all accounts and holdings', icon: 'trash', group: 'Actions', run: () => { void resetDemo().catch(() => undefined); onClose() } },
      { id: 'act-theme-tokyo', label: 'Theme: Tokyo Night', hint: 'Switch terminal palette', icon: 'palette', group: 'Appearance', run: () => { setTheme('tokyo'); onClose() } },
      { id: 'act-theme-amber', label: 'Theme: Bloomberg Amber', hint: 'Switch terminal palette', icon: 'palette', group: 'Appearance', run: () => { setTheme('amber'); onClose() } },
    ]
    const term = query.trim().toLowerCase()
    if (!term) return commands
    return commands.filter((entry) => `${entry.label} ${entry.hint} ${entry.group}`.toLowerCase().includes(term))
  }, [query, refreshAll, seedDemo, resetDemo, setTheme, setView, onClose])

  const quickTickers = useMemo<TickerMatch[]>(() => {
    if (!data) return []
    const seen = new Set<string>()
    const out: TickerMatch[] = []
    const push = (symbol: string, name: string, category: string) => {
      const clean = symbol.toUpperCase()
      if (!clean || seen.has(clean)) return
      seen.add(clean)
      out.push({ Symbol: clean, Name: name || clean, Exchange: '', Type: 'EQUITY', Category: category })
    }
    data.global_summary.Holdings.forEach((holding) => push(holding.Symbol, holding.Name, 'Holding'))
    Object.values(data.watchlist).forEach((item) => push(item.Symbol, item.Name, 'Watchlist'))
    data.market_tape.forEach((item) => push(item.symbol, item.label, 'Tape'))
    return out.slice(0, 12)
  }, [data])

  const tickerEntries = useMemo<PaletteEntry[]>(() => {
    const source = query.trim() ? tickers : quickTickers
    const seen = new Set<string>()
    return source
      .filter((ticker) => {
        if (seen.has(ticker.Symbol)) return false
        seen.add(ticker.Symbol)
        return true
      })
      .slice(0, 9)
      .map((ticker) => ({
        id: `ticker-${ticker.Symbol}`,
        label: ticker.Symbol,
        hint: `${ticker.Name}${ticker.Exchange ? ` · ${ticker.Exchange}` : ''} · Enter DES / ⌘↵ Backtest`,
        icon: 'quote' as IconName,
        group: query.trim() ? 'Ticker results' : 'Quick access',
        run: (modifier?: boolean) => {
          if (modifier) openBacktest(ticker.Symbol)
          else openSymbol(ticker.Symbol)
          onClose()
        },
      }))
  }, [query, tickers, quickTickers, openBacktest, openSymbol, onClose])

  const entries = useMemo(() => [...commandEntries, ...tickerEntries], [commandEntries, tickerEntries])

  useEffect(() => {
    setActive(0)
  }, [query, entries.length])

  useEffect(() => {
    const element = document.getElementById(`palette-entry-${active}`)
    element?.scrollIntoView({ block: 'nearest' })
  }, [active])

  if (!open) return null

  const groups = entries.reduce<Record<string, { entry: PaletteEntry; index: number }[]>>((acc, entry, index) => {
    acc[entry.group] = acc[entry.group] ?? []
    acc[entry.group].push({ entry, index })
    return acc
  }, {})

  const handleKeyDown = (event: KeyboardEvent) => {
    if (event.key === 'ArrowDown') {
      event.preventDefault()
      setActive((current) => (entries.length === 0 ? 0 : (current + 1) % entries.length))
    } else if (event.key === 'ArrowUp') {
      event.preventDefault()
      setActive((current) => (entries.length === 0 ? 0 : (current - 1 + entries.length) % entries.length))
    } else if (event.key === 'Enter') {
      event.preventDefault()
      const entry = entries[active]
      if (!entry) return
      if (entry.id.startsWith('ticker-')) {
        const symbol = entry.label
        if (event.metaKey || event.ctrlKey) {
          openBacktest(symbol)
        } else {
          openSymbol(symbol)
        }
        onClose()
      } else {
        entry.run(event.metaKey || event.ctrlKey)
      }
    } else if (event.key === 'Escape') {
      event.preventDefault()
      onClose()
    }
  }

  return (
    <div className="palette-backdrop" onMouseDown={onClose} role="presentation">
      <div className="palette" role="dialog" aria-modal="true" aria-label="Command palette" onMouseDown={(event) => event.stopPropagation()}>
        <div className="palette-input-row">
          <span className="palette-prompt">&lt;GO&gt;</span>
          <input
            ref={inputRef}
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            onKeyDown={handleKeyDown}
            placeholder="Ticker, strategy, workspace or command…"
            spellCheck={false}
            autoComplete="off"
          />
          {searching && <span className="palette-searching">SEARCHING…</span>}
          <kbd>ESC</kbd>
        </div>

        <div className="palette-results" ref={listRef}>
          {entries.length === 0 && (
            <div className="palette-empty">{searching ? 'Scanning market universe…' : 'No matches. Try NVDA, SPY, NEWS or QUANT.'}</div>
          )}
          {Object.entries(groups).map(([group, items]) => (
            <div className="palette-group" key={group}>
              <div className="palette-group-label">{group}</div>
              {items.map(({ entry, index }) => (
                <button
                  key={entry.id}
                  id={`palette-entry-${index}`}
                  type="button"
                  className={`palette-entry ${index === active ? 'active' : ''}`}
                  onMouseEnter={() => setActive(index)}
                  onClick={(event) => {
                    if (entry.id.startsWith('ticker-')) {
                      if (event.metaKey || event.ctrlKey) openBacktest(entry.label)
                      else openSymbol(entry.label)
                      onClose()
                    } else {
                      entry.run(event.metaKey || event.ctrlKey)
                    }
                  }}
                >
                  <span className="palette-entry-icon">
                    <Icon name={entry.icon} size={15} />
                  </span>
                  <span className="palette-entry-label">{entry.label}</span>
                  <span className="palette-entry-hint">{entry.hint}</span>
                  {index === active && <Icon name="chevron-right" size={14} />}
                </button>
              ))}
            </div>
          ))}
        </div>

        <div className="palette-footer">
          <span><kbd>↑</kbd><kbd>↓</kbd> navigate</span>
          <span><kbd>↵</kbd> open</span>
          <span><kbd>⌘</kbd><kbd>↵</kbd> backtest</span>
          <span className="palette-footer-brand">MYRIDA <b>&lt;GO&gt;</b></span>
        </div>
      </div>
    </div>
  )
}
