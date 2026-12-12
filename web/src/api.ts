import type {
  Account,
  AgentDone,
  AgentStatus,
  HealthResponse,
  Holding,
  NewsResponse,
  DividendResult,
  PaperLedgerEntry,
  PaperOrder,
  PriceAlert,
  QuantStrategy,
  ServerMonitorLayout,
  TickerMatch,
  WorkspaceParams,
  WorkspaceResponse,
} from './types'

const SERVER_KEY = 'myrida.web.server'

export function getServerBase(): string {
  try {
    return (localStorage.getItem(SERVER_KEY) ?? '').replace(/\/+$/, '')
  } catch {
    return ''
  }
}

export function setServerBase(base: string): void {
  try {
    const clean = base.trim().replace(/\/+$/, '')
    if (clean) localStorage.setItem(SERVER_KEY, clean)
    else localStorage.removeItem(SERVER_KEY)
  } catch {
    /* storage unavailable */
  }
}

export function serverLabel(): string {
  const base = getServerBase()
  if (!base) return window.location.host || '127.0.0.1:7788'
  return base.replace(/^https?:\/\//, '')
}

function withBase(path: string): string {
  return `${getServerBase()}${path}`
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers)
  headers.set('Accept', 'application/json')
  if (init.body) headers.set('Content-Type', 'application/json')

  let response: Response
  try {
    response = await fetch(withBase(path), { ...init, headers })
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') throw error
    throw new Error('Cannot reach myrida-server. Is the daemon running on 127.0.0.1:7788?')
  }

  if (!response.ok) {
    const raw = await response.text().catch(() => '')
    let message = raw
    try {
      const parsed = JSON.parse(raw) as { error?: string }
      if (parsed.error) message = parsed.error
    } catch {
      /* keep raw */
    }
    throw new Error(message || `Server returned HTTP ${response.status}`)
  }

  if (response.status === 204) return undefined as T
  const text = await response.text()
  if (!text) return undefined as T
  return JSON.parse(text) as T
}

export function streamUrl(): string {
  return `${getServerBase()}/api/v1/stream`
}

export function riskCsvUrl(): string {
  return `${getServerBase()}/api/v1/export/risk.csv`
}

export function ordersCsvUrl(): string {
  return `${getServerBase()}/api/v1/orders/export.csv`
}

export function listMonitorLayouts(signal?: AbortSignal): Promise<ServerMonitorLayout[]> {
  return request<ServerMonitorLayout[]>('/api/v1/monitor/layouts', { signal })
}

export function saveMonitorLayout(name: string, config: { panels: Record<string, unknown> }): Promise<ServerMonitorLayout> {
  return request<ServerMonitorLayout>('/api/v1/monitor/layouts', {
    method: 'POST',
    body: JSON.stringify({ name, config }),
  })
}

export function deleteMonitorLayout(id: number): Promise<{ status: string }> {
  return request(`/api/v1/monitor/layouts/${id}`, { method: 'DELETE' })
}

export function listPaperOrders(signal?: AbortSignal): Promise<PaperOrder[]> {
  return request<PaperOrder[]>('/api/v1/orders?limit=100', { signal })
}

export function createPriceAlert(input: {
  symbol: string
  condition: 'ABOVE' | 'BELOW'
  target: number
  note?: string
}): Promise<PriceAlert> {
  return request<PriceAlert>('/api/v1/alerts', {
    method: 'POST',
    body: JSON.stringify({
      symbol: input.symbol,
      condition: input.condition,
      target: input.target,
      note: input.note ?? '',
    }),
  })
}

export function deletePriceAlert(id: number): Promise<{ status: string }> {
  return request(`/api/v1/alerts/${id}`, { method: 'DELETE' })
}

export function rearmPriceAlert(id: number): Promise<PriceAlert> {
  return request<PriceAlert>(`/api/v1/alerts/${id}/rearm`, { method: 'POST' })
}

export function listPriceAlerts(signal?: AbortSignal): Promise<PriceAlert[]> {
  return request<PriceAlert[]>('/api/v1/alerts', { signal })
}

export function createPaperOrder(input: {
  accountId: number
  symbol: string
  side: 'BUY' | 'SELL' | 'SHORT' | 'COVER'
  orderType: 'MARKET' | 'LIMIT'
  quantity: number
  limitPrice?: number | null
  strategy?: string
  notes?: string
}): Promise<PaperOrder> {
  return request<PaperOrder>('/api/v1/orders', {
    method: 'POST',
    body: JSON.stringify({
      account_id: input.accountId,
      symbol: input.symbol,
      side: input.side,
      order_type: input.orderType,
      quantity: input.quantity,
      ...(input.limitPrice !== undefined && input.limitPrice !== null ? { limit_price: input.limitPrice } : {}),
      strategy: input.strategy ?? 'Manual',
      notes: input.notes ?? '',
    }),
  })
}

export function listPaperLedger(signal?: AbortSignal): Promise<PaperLedgerEntry[]> {
  return request<PaperLedgerEntry[]>('/api/v1/paper/ledger?limit=50', { signal })
}

export function postPaperDividend(input: { symbol: string; perShare: number; notes?: string }): Promise<DividendResult> {
  return request<DividendResult>('/api/v1/paper/dividends', {
    method: 'POST',
    body: JSON.stringify({ symbol: input.symbol, per_share: input.perShare, notes: input.notes ?? '' }),
  })
}

export function cancelPaperOrder(id: number): Promise<PaperOrder> {
  return request<PaperOrder>(`/api/v1/orders/${id}/cancel`, { method: 'POST' })
}

export function fillPaperOrder(id: number): Promise<PaperOrder> {
  return request<PaperOrder>(`/api/v1/orders/${id}/fill`, { method: 'POST' })
}

export function getHealth(signal?: AbortSignal): Promise<HealthResponse> {
  return request<HealthResponse>('/api/v1/health', { signal })
}

export function getWorkspace(params: WorkspaceParams, signal?: AbortSignal): Promise<WorkspaceResponse> {
  const query = new URLSearchParams({
    filter_account_id: String(params.accountId),
    range: params.range,
    discover_cat: params.discoverCat,
    discover_sort: params.discoverSort,
    strategy_id: String(params.strategyId),
    bt_symbol: params.btSymbol,
    bt_range: params.btRange,
    quote_symbol: params.quoteSymbol,
    quote_range: params.quoteRange,
  })
  return request<WorkspaceResponse>(`/api/v1/workspace?${query.toString()}`, { signal })
}

export function getNews(symbols: string[], signal?: AbortSignal, q = '', limit = 60): Promise<NewsResponse> {
  const query = new URLSearchParams({ symbols: symbols.join(','), limit: String(limit) })
  if (q) query.set('q', q)
  return request<NewsResponse>(`/api/v1/news?${query.toString()}`, { signal })
}

export function searchTickers(query: string, signal?: AbortSignal): Promise<TickerMatch[]> {
  return request<TickerMatch[]>(`/api/v1/tickers/search?q=${encodeURIComponent(query)}`, { signal })
}

export function toggleWatchlist(symbol: string, name: string): Promise<{ symbol: string; added: boolean }> {
  return request('/api/v1/watchlist/toggle', {
    method: 'POST',
    body: JSON.stringify({ symbol, name }),
  })
}

export function refreshWorkspace(includeHistory = true, extraSymbols: string[] = []): Promise<{ status: string }> {
  return request('/api/v1/refresh', {
    method: 'POST',
    body: JSON.stringify({ include_history: includeHistory, extra_symbols: extraSymbols, history_range: '1Y' }),
  })
}

export function updateSettings(patch: Record<string, unknown>): Promise<{ status: string }> {
  return request('/api/v1/settings', { method: 'POST', body: JSON.stringify(patch) })
}

export function seedDemoPortfolio(): Promise<{ status: string }> {
  return request('/api/v1/onboarding/demo', { method: 'POST' })
}

export function resetPortfolio(): Promise<{ status: string }> {
  return request('/api/v1/onboarding/reset', { method: 'POST' })
}

export function createAccount(input: {
  name: string
  type: 'BANK' | 'BROKER'
  currency: string
  cash: number
}): Promise<Account> {
  return request('/api/v1/accounts', {
    method: 'POST',
    body: JSON.stringify({
      name: input.name,
      type: input.type,
      currency: input.currency,
      cash_balance: input.cash,
    }),
  })
}

export function updateAccount(account: Account, cash: number): Promise<{ status: string }> {
  return request(`/api/v1/accounts/${account.ID}`, {
    method: 'PUT',
    body: JSON.stringify({
      name: account.Name,
      currency: account.Currency,
      cash_balance: cash,
    }),
  })
}

export function deleteAccount(id: number): Promise<{ status: string }> {
  return request(`/api/v1/accounts/${id}`, { method: 'DELETE' })
}

export function upsertHolding(input: {
  accountId: number
  symbol: string
  shares: number
  avgCost?: number | null
}): Promise<Holding> {
  return request('/api/v1/holdings', {
    method: 'POST',
    body: JSON.stringify({
      account_id: input.accountId,
      symbol: input.symbol,
      shares: input.shares,
      ...(input.avgCost !== undefined && input.avgCost !== null ? { avg_cost: input.avgCost } : {}),
    }),
  })
}

export function updateHolding(id: number, shares: number, avgCost: number | null): Promise<{ status: string }> {
  return request(`/api/v1/holdings/${id}`, {
    method: 'PUT',
    body: JSON.stringify({
      shares,
      ...(avgCost !== null ? { avg_cost: avgCost } : {}),
    }),
  })
}

export function deleteHolding(id: number): Promise<{ status: string }> {
  return request(`/api/v1/holdings/${id}`, { method: 'DELETE' })
}

export function saveStrategy(strategy: QuantStrategy): Promise<QuantStrategy> {
  return request('/api/v1/strategies', {
    method: 'POST',
    body: JSON.stringify(strategy),
  })
}

export function deleteStrategy(id: number): Promise<{ status: string }> {
  return request(`/api/v1/strategies/${id}`, { method: 'DELETE' })
}

export function exportWorkspace(input: {
  btSymbol: string
  btRange: string
  strategyId: number
}): Promise<{ portfolio_csv_path: string; tearsheet_json_path: string }> {
  return request('/api/v1/export', {
    method: 'POST',
    body: JSON.stringify({
      bt_symbol: input.btSymbol,
      bt_range: input.btRange,
      strategy_id: input.strategyId,
    }),
  })
}

export function getAgentStatus(signal?: AbortSignal): Promise<AgentStatus> {
  return request<AgentStatus>('/api/v1/agent/status', { signal })
}

interface AgentStreamOptions {
  sessionId: string
  message: string
  signal?: AbortSignal
  onSession?: (sessionId: string) => void
  onEvent?: (event: Record<string, unknown>) => void
  onDone?: (done: AgentDone) => void
  onError?: (message: string) => void
}

function dispatchAgentChunk(chunk: string, options: AgentStreamOptions): void {
  let eventName = ''
  const dataLines: string[] = []
  for (const rawLine of chunk.split('\n')) {
    const line = rawLine.endsWith('\r') ? rawLine.slice(0, -1) : rawLine
    if (line.startsWith('event:')) eventName = line.slice(6).trim()
    else if (line.startsWith('data:')) dataLines.push(line.slice(5).trimStart())
  }
  if (dataLines.length === 0) return
  let payload: Record<string, unknown>
  try {
    payload = JSON.parse(dataLines.join('\n')) as Record<string, unknown>
  } catch {
    return
  }
  if (eventName === 'session') {
    const id = typeof payload.session_id === 'string' ? payload.session_id : ''
    if (id) options.onSession?.(id)
    return
  }
  if (eventName === 'done') {
    options.onDone?.({
      exit_code: Number(payload.exit_code ?? 0),
      cancelled: Boolean(payload.cancelled),
      ...(typeof payload.error === 'string' ? { error: payload.error } : {}),
    })
    return
  }
  if (eventName === 'error') {
    options.onError?.(typeof payload.message === 'string' ? payload.message : 'Agent error')
    return
  }
  options.onEvent?.(payload)
}

export async function streamAgentChat(options: AgentStreamOptions): Promise<void> {
  let response: Response
  try {
    response = await fetch(withBase('/api/v1/agent/chat'), {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'text/event-stream' },
      body: JSON.stringify({ session_id: options.sessionId, message: options.message }),
      signal: options.signal,
    })
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') throw error
    throw new Error('Cannot reach the Myrida agent gateway. Is myrida-server running?')
  }
  if (!response.ok) {
    const raw = await response.text().catch(() => '')
    let message = raw
    try {
      const parsed = JSON.parse(raw) as { error?: string }
      if (parsed.error) message = parsed.error
    } catch {
      /* keep raw */
    }
    throw new Error(message || `Agent returned HTTP ${response.status}`)
  }
  const reader = response.body?.getReader()
  if (!reader) throw new Error('Agent stream is not available in this browser')
  const decoder = new TextDecoder()
  let buffer = ''
  try {
    while (true) {
      const { value, done } = await reader.read()
      if (done) break
      buffer += decoder.decode(value, { stream: true })
      let boundary = buffer.indexOf('\n\n')
      while (boundary !== -1) {
        const chunk = buffer.slice(0, boundary)
        buffer = buffer.slice(boundary + 2)
        dispatchAgentChunk(chunk, options)
        boundary = buffer.indexOf('\n\n')
      }
    }
    buffer += decoder.decode()
    if (buffer.trim()) dispatchAgentChunk(buffer, options)
  } finally {
    reader.releaseLock()
  }
}
