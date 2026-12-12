import {
  createContext,
  startTransition,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from 'react'
import * as api from './api'
import { money, num } from './format'
import type { WorkspaceMode } from './navigation'
import type {
  HealthResponse,
  LiveSnapshot,
  NewsItem,
  PriceAlert,
  TimeRange,
  ViewKey,
  WorkspaceParams,
  WorkspaceResponse,
} from './types'

type ToastTone = 'info' | 'success' | 'error'

interface Toast {
  id: number
  message: string
  tone: ToastTone
}

interface TerminalContextValue {
  // connection
  health: HealthResponse | null
  online: boolean
  checkingConnection: boolean
  serverBase: string
  serverLabel: string
  connect: (url: string) => void
  retryConnection: () => void
  // workspace
  data: WorkspaceResponse | null
  loading: boolean
  syncing: boolean
  error: string | null
  softError: string | null
  lastUpdated: Date | null
  latencyMs: number | null
  live: LiveSnapshot | null
  streamConnected: boolean
  params: WorkspaceParams
  updateParams: (patch: Partial<WorkspaceParams>) => void
  reload: () => void
  refreshAll: () => Promise<void>
  runAction: (successMessage: string, action: () => Promise<unknown>) => Promise<void>
  seedDemo: () => Promise<void>
  resetDemo: () => Promise<void>
  toggleWatch: (symbol: string, name: string) => Promise<void>
  // navigation
  view: ViewKey
  setView: (view: ViewKey) => void
  openSymbol: (symbol: string) => void
  openBacktest: (symbol: string) => void
  setRange: (range: TimeRange) => void
  // news
  news: NewsItem[]
  newsFetchedAt: string | null
  newsLoading: boolean
  newsError: string | null
  refreshNews: () => void
  // chrome
  theme: string
  setTheme: (theme: string) => void
  mode: WorkspaceMode
  setMode: (mode: WorkspaceMode) => void
  toasts: Toast[]
  notify: (message: string, tone?: ToastTone) => void
  dismissToast: (id: number) => void
}

const TerminalContext = createContext<TerminalContextValue | null>(null)

const DEFAULT_PARAMS: WorkspaceParams = {
  accountId: 0,
  range: '1M',
  discoverCat: 'All',
  discoverSort: 'Quant Score',
  strategyId: 0,
  btSymbol: 'NVDA',
  btRange: '1Y',
  quoteSymbol: 'NVDA',
  quoteRange: '1Y',
}

const VIEW_KEYS: ViewKey[] = ['overview', 'portfolio', 'discover', 'quant', 'quote', 'news', 'inbox', 'agent', 'risk', 'monitor']
const RANGE_VALUES: TimeRange[] = ['1W', '1M', '1Y', '2Y', '5Y', 'ALL']

function isViewKey(value: string | undefined): value is ViewKey {
  return value !== undefined && (VIEW_KEYS as string[]).includes(value)
}

function isRange(value: string | null): value is TimeRange {
  return value !== null && (RANGE_VALUES as string[]).includes(value)
}

interface ParsedRoute {
  view: ViewKey
  params: Partial<WorkspaceParams>
}

// Hash routes keep deep links, refreshes and back/forward useful without
// adding a router dependency. Path segments stay readable; filters live in the
// query string.
function parseRoute(hash: string): ParsedRoute {
  const clean = hash.replace(/^#\/?/, '')
  const [pathPart, queryPart = ''] = clean.split('?')
  const segments = pathPart
    .split('/')
    .filter(Boolean)
    .map((segment) => {
      try {
        return decodeURIComponent(segment)
      } catch {
        return segment
      }
    })
  const view = isViewKey(segments[0]) ? segments[0] : 'overview'
  const query = new URLSearchParams(queryPart)
  const params: Partial<WorkspaceParams> = {}

  const account = Number.parseInt(query.get('account') ?? '', 10)
  if (Number.isFinite(account) && account >= 0) params.accountId = account

  const range = query.get('range')
  if (isRange(range)) params.range = range

  const strategy = Number.parseInt(query.get('strategy') ?? '', 10)
  if (Number.isFinite(strategy) && strategy >= 0) params.strategyId = strategy

  if (view === 'quote') {
    const symbol = (segments[1] || query.get('symbol') || '').trim().toUpperCase()
    if (symbol) params.quoteSymbol = symbol
    if (isRange(range)) params.quoteRange = range
  } else if (view === 'quant') {
    const symbol = (query.get('symbol') || segments[1] || '').trim().toUpperCase()
    if (symbol) params.btSymbol = symbol
    if (isRange(range)) params.btRange = range
  } else if (view === 'discover') {
    const category = query.get('cat')
    const sort = query.get('sort')
    if (category) params.discoverCat = category
    if (sort) params.discoverSort = sort
  }

  return { view, params }
}

function buildHash(view: ViewKey, params: WorkspaceParams): string {
  const query = new URLSearchParams()
  if (view === 'overview') {
    query.set('account', String(params.accountId))
    query.set('range', params.range)
    return `#/overview?${query.toString()}`
  }
  if (view === 'portfolio') {
    query.set('account', String(params.accountId))
    return `#/portfolio?${query.toString()}`
  }
  if (view === 'discover') {
    query.set('cat', params.discoverCat)
    query.set('sort', params.discoverSort)
    query.set('strategy', String(params.strategyId))
    return `#/discover?${query.toString()}`
  }
  if (view === 'quant') {
    query.set('symbol', params.btSymbol || 'NVDA')
    query.set('range', params.btRange)
    query.set('strategy', String(params.strategyId))
    return `#/quant?${query.toString()}`
  }
  if (view === 'quote') {
    query.set('range', params.quoteRange)
    return `#/quote/${encodeURIComponent(params.quoteSymbol || 'NVDA')}?${query.toString()}`
  }
  return `#/${view}`
}

const SERVER_THEMES: Record<string, string> = {
  amber: 'bloomberg_amber',
  tokyo: 'tokyo_night',
  matrix: 'matrix_green',
  ice: 'nordic_frost',
  rose: 'rose_pine',
}

function readTheme(): string {
  try {
    return localStorage.getItem('myrida.web.theme') ?? 'amber'
  } catch {
    return 'amber'
  }
}

function readMode(): WorkspaceMode {
  try {
    return localStorage.getItem('myrida.web.mode') === 'pro' ? 'pro' : 'simple'
  } catch {
    return 'simple'
  }
}

// Go marshals nil slices as null. Normalize the dashboard payload once so
// empty-book first runs never crash on a null holdings/accounts list.
function normalizeWorkspace(response: WorkspaceResponse): WorkspaceResponse {
  const normalizeSummary = (summary: WorkspaceResponse['global_summary']) => ({
    ...summary,
    Accounts: summary?.Accounts ?? [],
    Holdings: summary?.Holdings ?? [],
  })
  return {
    ...response,
    accounts: response.accounts ?? [],
    holdings: response.holdings ?? [],
    market_tape: response.market_tape ?? [],
    watchlist: response.watchlist ?? {},
    strategies: response.strategies ?? [],
    price_alerts: response.price_alerts ?? [],
    screener_rows: response.screener_rows ?? [],
    holding_sparklines: response.holding_sparklines ?? {},
    global_summary: normalizeSummary(response.global_summary),
    scoped_summary: normalizeSummary(response.scoped_summary),
    global_history: { ...response.global_history, Points: response.global_history?.Points ?? [] },
    scoped_history: { ...response.scoped_history, Points: response.scoped_history?.Points ?? [] },
  }
}

function resetScroll(): void {
  if (typeof window === 'undefined') return
  const behavior: ScrollBehavior = window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth'
  document.getElementById('workspace')?.scrollTo({ top: 0, behavior })
  window.scrollTo({ top: 0, behavior })
}

export function TerminalProvider({ children }: { children: ReactNode }) {
  const [health, setHealth] = useState<HealthResponse | null>(null)
  const [checkingConnection, setCheckingConnection] = useState(true)
  const [serverBase, setServerBaseState] = useState(api.getServerBase())
  const [healthTick, setHealthTick] = useState(0)

  const [data, setData] = useState<WorkspaceResponse | null>(null)
  const [loading, setLoading] = useState(true)
  const [syncing, setSyncing] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [softError, setSoftError] = useState<string | null>(null)
  const [lastUpdated, setLastUpdated] = useState<Date | null>(null)
  const [latencyMs, setLatencyMs] = useState<number | null>(null)
  const [live, setLive] = useState<LiveSnapshot | null>(null)
  const [streamConnected, setStreamConnected] = useState(false)
  const [initialRoute] = useState<ParsedRoute>(() =>
    parseRoute(typeof window !== 'undefined' ? window.location.hash : ''),
  )
  const [params, setParams] = useState<WorkspaceParams>(() => ({ ...DEFAULT_PARAMS, ...initialRoute.params }))
  const [reloadTick, setReloadTick] = useState(0)
  const [view, setViewState] = useState<ViewKey>(initialRoute.view)

  const [news, setNews] = useState<NewsItem[]>([])
  const [newsFetchedAt, setNewsFetchedAt] = useState<string | null>(null)
  const [newsLoading, setNewsLoading] = useState(false)
  const [newsError, setNewsError] = useState<string | null>(null)
  const [newsTick, setNewsTick] = useState(0)

  const [theme, setThemeState] = useState(readTheme)
  const [mode, setModeState] = useState<WorkspaceMode>(readMode)
  const [toasts, setToasts] = useState<Toast[]>([])

  const dataRef = useRef<WorkspaceResponse | null>(null)
  const paramsRef = useRef(params)
  const newsSymbolsRef = useRef<string[]>([])
  const notifiedSoftErrorRef = useRef<string | null>(null)
  const lastViewRef = useRef<ViewKey>(view)
  const lastHashRef = useRef(typeof window !== 'undefined' ? window.location.hash : '')
  const liveSignatureRef = useRef('')

  useEffect(() => {
    dataRef.current = data
  }, [data])

  useEffect(() => {
    paramsRef.current = params
  }, [params])

  useEffect(() => {
    document.documentElement.dataset.theme = theme
    try {
      localStorage.setItem('myrida.web.theme', theme)
    } catch {
      /* ignore */
    }
  }, [theme])

  const notify = useCallback((message: string, tone: ToastTone = 'info') => {
    const id = Date.now() + Math.random()
    setToasts((current) => [...current.slice(-3), { id, message, tone }])
    window.setTimeout(() => {
      setToasts((current) => current.filter((toast) => toast.id !== id))
    }, 4600)
  }, [])

  const dismissToast = useCallback((id: number) => {
    setToasts((current) => current.filter((toast) => toast.id !== id))
  }, [])

  const retryConnection = useCallback(() => {
    setCheckingConnection(true)
    setHealthTick((value) => value + 1)
  }, [])

  const connect = useCallback((url: string) => {
    api.setServerBase(url)
    setServerBaseState(api.getServerBase())
    setHealth(null)
    setData(null)
    dataRef.current = null
    setError(null)
    setLoading(true)
    setCheckingConnection(true)
    setHealthTick((value) => value + 1)
  }, [])

  // Live quote/event feed. The stream pushes a lightweight snapshot every
  // five seconds; we only update React state when the actual market payload
  // changes, so the terminal does not re-render on every heartbeat.
  useEffect(() => {
    if (typeof window === 'undefined') return
    if (!health) {
      setLive(null)
      setStreamConnected(false)
      liveSignatureRef.current = ''
      return
    }
    if (typeof EventSource === 'undefined') {
      setStreamConnected(false)
      return
    }
    const source = new EventSource(api.streamUrl())
    const handle = (event: Event) => {
      try {
        const snapshot = JSON.parse((event as MessageEvent).data) as LiveSnapshot
        const signature = JSON.stringify([
          snapshot.last_sync_at,
          snapshot.net_worth,
          snapshot.day_change_base,
          snapshot.day_change_pct,
          snapshot.market_tape.map((item) => [item.symbol, item.price, item.day_change_pct]),
          snapshot.positions.map((item) => [item.symbol, item.price, item.day_change_pct, item.value_base]),
        ])
        if (signature === liveSignatureRef.current) return
        liveSignatureRef.current = signature
        startTransition(() => setLive(snapshot))
      } catch {
        /* ignore malformed heartbeat */
      }
    }
    source.onopen = () => setStreamConnected(true)
    source.onerror = () => setStreamConnected(false)
    source.addEventListener('snapshot', handle)
    source.addEventListener('tick', handle)
    const handleAlert = (event: Event) => {
      try {
        const alerts = JSON.parse((event as MessageEvent).data) as PriceAlert[]
        if (!Array.isArray(alerts) || alerts.length === 0) return
        for (const alert of alerts) {
          const target = num(alert.target)
          const last = num(alert.triggered_price ?? alert.last_price)
          const currency = health.base_currency
          notify(
            `ALERT · ${alert.symbol} ${alert.condition === 'ABOVE' ? 'crossed above' : 'crossed below'} ${money(target, { currency })}${last > 0 ? ` · last ${money(last, { currency })}` : ''}`,
            'success',
          )
        }
        setReloadTick((value) => value + 1)
      } catch {
        /* ignore malformed alert frame */
      }
    }
    source.addEventListener('alert', handleAlert)
    return () => {
      source.removeEventListener('snapshot', handle)
      source.removeEventListener('tick', handle)
      source.removeEventListener('alert', handleAlert)
      source.close()
      setStreamConnected(false)
    }
  }, [health, serverBase, notify])

  // Keep the address bar in sync; view changes become history entries,
  // filter changes replace the current entry.
  useEffect(() => {
    if (typeof window === 'undefined') return
    const nextHash = buildHash(view, params)
    if (nextHash === window.location.hash) {
      lastHashRef.current = nextHash
      return
    }
    if (lastViewRef.current !== view) {
      window.history.pushState(null, '', nextHash)
    } else {
      window.history.replaceState(null, '', nextHash)
    }
    lastViewRef.current = view
    lastHashRef.current = nextHash
  }, [view, params])

  // Apply browser back/forward and manual hash edits.
  useEffect(() => {
    if (typeof window === 'undefined') return
    const applyRoute = () => {
      const hash = window.location.hash
      if (hash === lastHashRef.current) return
      lastHashRef.current = hash
      const route = parseRoute(hash)
      lastViewRef.current = route.view
      setViewState(route.view)
      setParams((current) => ({ ...current, ...route.params }))
      resetScroll()
    }
    window.addEventListener('popstate', applyRoute)
    window.addEventListener('hashchange', applyRoute)
    return () => {
      window.removeEventListener('popstate', applyRoute)
      window.removeEventListener('hashchange', applyRoute)
    }
  }, [])

  // Health probe / reconnection.
  useEffect(() => {
    const controller = new AbortController()
    let cancelled = false
    api
      .getHealth(controller.signal)
      .then((response) => {
        if (cancelled) return
        setHealth(response)
        setCheckingConnection(false)
        setError(null)
      })
      .catch((err: unknown) => {
        if (cancelled || (err instanceof DOMException && err.name === 'AbortError')) return
        setHealth(null)
        setCheckingConnection(false)
        setLoading(false)
        setError(err instanceof Error ? err.message : 'Cannot reach myrida-server')
      })
    return () => {
      cancelled = true
      controller.abort()
    }
  }, [serverBase, healthTick])

  // Workspace fetch. Keeps the previous frame while refreshing so navigation
  // and live updates never blank the terminal.
  useEffect(() => {
    if (!health) return
    const controller = new AbortController()
    let cancelled = false
    const hasData = dataRef.current !== null
    if (!hasData) setLoading(true)
    setSyncing(true)
    const timer = window.setTimeout(
      () => {
        const startedAt = performance.now()
        api
          .getWorkspace(paramsRef.current, controller.signal)
          .then((response) => {
            if (cancelled) return
            setLatencyMs(Math.round(performance.now() - startedAt))
            startTransition(() => {
              setData(normalizeWorkspace(response))
              setError(null)
              setSoftError(null)
              setLastUpdated(new Date())
              notifiedSoftErrorRef.current = null
            })
          })
          .catch((err: unknown) => {
            if (cancelled || (err instanceof DOMException && err.name === 'AbortError')) return
            const message = err instanceof Error ? err.message : 'Workspace sync failed'
            if (dataRef.current) {
              setSoftError(message)
              if (notifiedSoftErrorRef.current !== message) {
                notifiedSoftErrorRef.current = message
                notify(`Sync interrupted — ${message}`, 'error')
              }
            } else {
              setError(message)
            }
          })
          .finally(() => {
            if (cancelled) return
            setLoading(false)
            setSyncing(false)
          })
      },
      hasData ? 90 : 0,
    )
    return () => {
      cancelled = true
      window.clearTimeout(timer)
      controller.abort()
    }
  }, [health, params, reloadTick, notify])

  // Live refresh loop.
  useEffect(() => {
    if (!health) return
    const timer = window.setInterval(() => {
      if (document.visibilityState === 'visible') setReloadTick((value) => value + 1)
    }, 45_000)
    return () => window.clearInterval(timer)
  }, [health])

  const symbolsKey = useMemo(() => {
    if (!data) return ''
    const seen = new Set<string>()
    const push = (symbol: string) => {
      const clean = symbol.trim().toUpperCase()
      if (clean && !seen.has(clean) && seen.size < 8) seen.add(clean)
    }
    data.holdings.forEach((holding) => push(holding.Symbol))
    Object.keys(data.watchlist).forEach(push)
    data.market_tape.forEach((item) => push(item.symbol))
    return Array.from(seen).join(',') || 'SPY,QQQ,NVDA'
  }, [data])

  const newsSymbols = useMemo(() => symbolsKey.split(','), [symbolsKey])
  newsSymbolsRef.current = newsSymbols

  useEffect(() => {
    if (!health || !symbolsKey) return
    const controller = new AbortController()
    let cancelled = false
    if (news.length === 0) setNewsLoading(true)
    api
      .getNews(newsSymbolsRef.current, controller.signal)
      .then((response) => {
        if (cancelled) return
        startTransition(() => {
          setNews(response.items)
          setNewsFetchedAt(response.fetched_at)
          setNewsError(null)
        })
      })
      .catch((err: unknown) => {
        if (cancelled || (err instanceof DOMException && err.name === 'AbortError')) return
        setNewsError(err instanceof Error ? err.message : 'News wire unavailable')
      })
      .finally(() => {
        if (!cancelled) setNewsLoading(false)
      })
    return () => {
      cancelled = true
      controller.abort()
    }
  }, [health, symbolsKey, newsTick])

  useEffect(() => {
    if (!health) return
    const timer = window.setInterval(() => setNewsTick((value) => value + 1), 120_000)
    return () => window.clearInterval(timer)
  }, [health])

  const reload = useCallback(() => setReloadTick((value) => value + 1), [])

  const updateParams = useCallback((patch: Partial<WorkspaceParams>) => {
    setParams((current) => ({ ...current, ...patch }))
  }, [])

  const setView = useCallback((next: ViewKey) => {
    startTransition(() => setViewState(next))
    resetScroll()
  }, [])

  const openSymbol = useCallback(
    (symbol: string) => {
      const clean = symbol.trim().toUpperCase()
      if (!clean) return
      startTransition(() => {
        setParams((current) => ({ ...current, quoteSymbol: clean }))
        setViewState('quote')
      })
      resetScroll()
    },
    [],
  )

  const openBacktest = useCallback(
    (symbol: string) => {
      const clean = symbol.trim().toUpperCase()
      if (!clean) return
      startTransition(() => {
        setParams((current) => ({ ...current, btSymbol: clean }))
        setViewState('quant')
      })
      resetScroll()
    },
    [],
  )

  const setRange = useCallback(
    (range: TimeRange) => {
      setParams((current) => ({ ...current, range }))
    },
    [],
  )

  const refreshAll = useCallback(async () => {
    try {
      await api.refreshWorkspace(true)
      notify('Refresh queued — pulling live quotes and history', 'info')
      window.setTimeout(() => setReloadTick((value) => value + 1), 1600)
    } catch (err) {
      notify(err instanceof Error ? err.message : 'Refresh failed', 'error')
    }
  }, [notify])

  const runAction = useCallback(
    async (successMessage: string, action: () => Promise<unknown>) => {
      try {
        await action()
        notify(successMessage, 'success')
        setReloadTick((value) => value + 1)
      } catch (err) {
        notify(err instanceof Error ? err.message : 'Action failed', 'error')
        throw err
      }
    },
    [notify],
  )

  const seedDemo = useCallback(async () => {
    await runAction('Demo desk loaded — seeding portfolio and market history', api.seedDemoPortfolio)
    window.setTimeout(() => setReloadTick((value) => value + 1), 2200)
  }, [runAction])

  const resetDemo = useCallback(async () => {
    await runAction('Portfolio reset', api.resetPortfolio)
  }, [runAction])

  const toggleWatch = useCallback(
    async (symbol: string, name: string) => {
      try {
        const result = await api.toggleWatchlist(symbol, name)
        notify(`${result.symbol} ${result.added ? 'added to' : 'removed from'} watchlist`, 'success')
        setReloadTick((value) => value + 1)
      } catch (err) {
        notify(err instanceof Error ? err.message : 'Watchlist update failed', 'error')
      }
    },
    [notify],
  )

  const setTheme = useCallback(
    (next: string) => {
      setThemeState(next)
      void api.updateSettings({ theme: SERVER_THEMES[next] ?? next }).catch(() => undefined)
    },
    [],
  )

  const setMode = useCallback((next: WorkspaceMode) => {
    setModeState(next)
    try {
      localStorage.setItem('myrida.web.mode', next)
    } catch {
      /* storage unavailable */
    }
  }, [])

  const refreshNews = useCallback(() => setNewsTick((value) => value + 1), [])

  const value = useMemo<TerminalContextValue>(
    () => ({
      health,
      online: health !== null,
      checkingConnection,
      serverBase,
      serverLabel: api.serverLabel(),
      connect,
      retryConnection,
      data,
      loading,
      syncing,
      error,
      softError,
      lastUpdated,
      latencyMs,
      live,
      streamConnected,
      params,
      updateParams,
      reload,
      refreshAll,
      runAction,
      seedDemo,
      resetDemo,
      toggleWatch,
      view,
      setView,
      openSymbol,
      openBacktest,
      setRange,
      news,
      newsFetchedAt,
      newsLoading,
      newsError,
      refreshNews,
      theme,
      setTheme,
      mode,
      setMode,
      toasts,
      notify,
      dismissToast,
    }),
    [
      health,
      checkingConnection,
      serverBase,
      connect,
      retryConnection,
      data,
      loading,
      syncing,
      error,
      softError,
      lastUpdated,
      latencyMs,
      live,
      streamConnected,
      params,
      updateParams,
      reload,
      refreshAll,
      runAction,
      seedDemo,
      resetDemo,
      toggleWatch,
      view,
      setView,
      openSymbol,
      openBacktest,
      setRange,
      news,
      newsFetchedAt,
      newsLoading,
      newsError,
      refreshNews,
      theme,
      setTheme,
      mode,
      setMode,
      toasts,
      notify,
      dismissToast,
    ],
  )

  return <TerminalContext.Provider value={value}>{children}</TerminalContext.Provider>
}

export function useTerminal(): TerminalContextValue {
  const context = useContext(TerminalContext)
  if (!context) throw new Error('useTerminal must be used inside TerminalProvider')
  return context
}
