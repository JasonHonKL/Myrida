import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react'
import * as api from '../api'
import { useDebouncedValue } from '../hooks'
import { ADVANCED_WORKSPACES, ALL_WORKSPACES, ESSENTIAL_WORKSPACES } from '../navigation'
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
    mode,
    setMode,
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
    const navEntry = (item: (typeof ALL_WORKSPACES)[number], group: string): PaletteEntry => ({
      id: `nav-${item.key}`,
      label: item.label,
      hint: mode === 'pro' ? `${item.code} · ${item.hint}` : item.hint,
      icon: item.icon,
      group,
      run: () => navigate(item.key),
    })
    const commands: PaletteEntry[] =
      mode === 'pro'
        ? ALL_WORKSPACES.map((item) => navEntry(item, 'Workspaces'))
        : [
            ...ESSENTIAL_WORKSPACES.map((item) => navEntry(item, 'Core workspaces')),
            ...ADVANCED_WORKSPACES.map((item) => navEntry(item, 'More workspaces')),
          ]

    commands.push(
      { id: 'act-refresh', label: 'Refresh market data', hint: 'Pull live quotes + OHLCV', icon: 'refresh', group: 'Actions', run: () => { void refreshAll(); onClose() } },
      { id: 'act-demo', label: 'Load demo desk', hint: 'Seed sample portfolio + history', icon: 'bolt', group: 'Actions', run: () => { void seedDemo().catch(() => undefined); onClose() } },
      { id: 'act-reset', label: 'Reset portfolio', hint: 'Clear all accounts and holdings', icon: 'trash', group: 'Actions', run: () => { void resetDemo().catch(() => undefined); onClose() } },
      {
        id: 'act-mode',
        label: mode === 'pro' ? 'Use Simple mode' : 'Use Pro mode',
        hint: mode === 'pro' ? 'Hide advanced workspaces and panels' : 'Show every workspace, function key and panel',
        icon: 'filter',
        group: 'View',
        run: () => {
          setMode(mode === 'pro' ? 'simple' : 'pro')
          onClose()
        },
      },
    )

    const term = query.trim().toLowerCase()
    if (!term) return commands
    return commands.filter((entry) => `${entry.label} ${entry.hint} ${entry.group}`.toLowerCase().includes(term))
  }, [mode, query, refreshAll, seedDemo, resetDemo, setMode, onClose])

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
    return out.slice(0, mode === 'pro' ? 12 : 6)
  }, [data, mode])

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
