import type { ScreenerRow } from './types'

export interface MarketInternals {
  total: number
  advancers: number
  decliners: number
  above20: number
  above50: number
  avgRsi: number
  dispersion: number
  avg1m: number
}

export function computeMarketInternals(rows: ScreenerRow[]): MarketInternals {
  const loaded = rows.filter((row) => row.HasData)
  const advancers = loaded.filter((row) => row.DayChangePct > 0).length
  const decliners = loaded.filter((row) => row.DayChangePct < 0).length
  const above20 = loaded.filter((row) => row.HasSMA20 && row.Price > row.SMA20).length
  const above50 = loaded.filter((row) => row.HasSMA50 && row.Price > row.SMA50).length
  const rsi = loaded.filter((row) => row.HasRSI).map((row) => row.RSI14)
  const changes = loaded.map((row) => row.DayChangePct)
  const avg = changes.length ? changes.reduce((sum, value) => sum + value, 0) / changes.length : 0
  const dispersion = changes.length
    ? Math.sqrt(changes.reduce((sum, value) => sum + (value - avg) ** 2, 0) / changes.length)
    : 0
  const avg1m = loaded.length ? loaded.reduce((sum, row) => sum + row.Return1MPct, 0) / loaded.length : 0
  const avgRsi = rsi.length ? rsi.reduce((sum, value) => sum + value, 0) / rsi.length : 0
  return { total: loaded.length, advancers, decliners, above20, above50, avgRsi, dispersion, avg1m }
}
