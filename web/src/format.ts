import type { Decimal } from './types'

export function num(value: Decimal | null | undefined): number {
  if (value === null || value === undefined || value === '') return 0
  const parsed = typeof value === 'number' ? value : Number.parseFloat(value)
  return Number.isFinite(parsed) ? parsed : 0
}

export function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value))
}

export function currencySymbol(currency: string): string {
  const symbols: Record<string, string> = {
    USD: '$',
    EUR: '€',
    GBP: '£',
    JPY: '¥',
    CNY: '¥',
    HKD: 'HK$',
    CAD: 'CA$',
    AUD: 'A$',
    SGD: 'S$',
    TWD: 'NT$',
    CHF: 'CHF ',
    KRW: '₩',
  }
  return symbols[currency?.toUpperCase()] ?? `${currency || 'USD'} `
}

interface MoneyOptions {
  compact?: boolean
  signed?: boolean
  decimals?: number
  currency?: string
}

export function money(value: Decimal | null | undefined, options: MoneyOptions = {}): string {
  const { compact = false, signed = false, currency = 'USD' } = options
  const amount = num(value)
  const abs = Math.abs(amount)
  const decimals =
    options.decimals ?? (currency === 'JPY' || currency === 'KRW' ? 0 : Math.abs(amount) >= 10000 ? 0 : 2)

  let formatted: string
  if (compact && abs >= 1000) {
    const units = [
      { limit: 1e12, suffix: 'T' },
      { limit: 1e9, suffix: 'B' },
      { limit: 1e6, suffix: 'M' },
      { limit: 1e3, suffix: 'K' },
    ]
    const unit = units.find((candidate) => abs >= candidate.limit) ?? units[units.length - 1]
    const scaled = abs / unit.limit
    formatted = `${currencySymbol(currency)}${scaled.toFixed(scaled >= 100 ? 0 : scaled >= 10 ? 1 : 2)}${unit.suffix}`
  } else {
    formatted = `${currencySymbol(currency)}${abs.toLocaleString('en-US', {
      minimumFractionDigits: decimals,
      maximumFractionDigits: decimals,
    })}`
  }

  if (amount < 0) return `-${formatted}`
  if (signed && amount > 0) return `+${formatted}`
  return formatted
}

export function pct(value: number | Decimal | null | undefined, signed = true, digits = 2): string {
  const amount = num(value)
  const body = `${Math.abs(amount).toFixed(digits)}%`
  if (amount < 0) return `-${body}`
  if (signed && amount > 0) return `+${body}`
  return body
}

export function ratio(value: number | null | undefined, digits = 2): string {
  const amount = num(value)
  if (!Number.isFinite(amount)) return '—'
  return amount.toFixed(digits)
}

export function shares(value: Decimal | null | undefined): string {
  const amount = num(value)
  return amount.toLocaleString('en-US', { maximumFractionDigits: 6 })
}

export function volume(value: number | null | undefined): string {
  const amount = num(value)
  if (amount >= 1e9) return `${(amount / 1e9).toFixed(2)}B`
  if (amount >= 1e6) return `${(amount / 1e6).toFixed(2)}M`
  if (amount >= 1e3) return `${(amount / 1e3).toFixed(1)}K`
  return amount.toFixed(0)
}

export type Tone = 'pos' | 'neg' | 'flat'

export function tone(value: number | Decimal | null | undefined): Tone {
  const amount = num(value)
  if (amount > 0.0000001) return 'pos'
  if (amount < -0.0000001) return 'neg'
  return 'flat'
}

export function arrow(value: number | Decimal | null | undefined): string {
  const t = tone(value)
  if (t === 'pos') return '▲'
  if (t === 'neg') return '▼'
  return '■'
}

export function scoreTone(score: number): Tone {
  if (score >= 67) return 'pos'
  if (score <= 45) return 'neg'
  return 'flat'
}

export function trendTone(label: string): Tone {
  if (label.includes('BULL') || label.includes('↑') || label.includes('RECOVER')) return 'pos'
  if (label.includes('BEAR') || label.includes('↓') || label.includes('PULLBACK')) return 'neg'
  return 'flat'
}

export function signalTone(rank: number): Tone {
  if (rank >= 2) return 'pos'
  if (rank === 0) return 'neg'
  return 'flat'
}

export function relativeTime(iso: string | null | undefined, now = Date.now()): string {
  if (!iso) return '—'
  const then = new Date(iso).getTime()
  if (!Number.isFinite(then)) return '—'
  const diff = Math.max(0, now - then)
  const minutes = Math.floor(diff / 60000)
  if (minutes < 1) return 'now'
  if (minutes < 60) return `${minutes}m ago`
  const hours = Math.floor(minutes / 60)
  if (hours < 24) return `${hours}h ago`
  const days = Math.floor(hours / 24)
  if (days < 7) return `${days}d ago`
  return new Date(iso).toLocaleDateString('en-US', { month: 'short', day: 'numeric' })
}

export function clock(date: Date, withSeconds = true): string {
  return date.toLocaleTimeString('en-GB', {
    hour: '2-digit',
    minute: '2-digit',
    ...(withSeconds ? { second: '2-digit' } : {}),
    hour12: false,
  })
}

export function dateLabel(iso: string | null | undefined): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (!Number.isFinite(d.getTime())) return '—'
  return d.toLocaleDateString('en-US', { month: 'short', day: '2-digit', year: 'numeric' })
}

export function shortDate(value: string): string {
  const d = new Date(value)
  if (!Number.isFinite(d.getTime())) return value
  return d.toLocaleDateString('en-US', { month: 'short', day: '2-digit' })
}

export function monthDay(value: string): string {
  const d = new Date(value)
  if (!Number.isFinite(d.getTime())) return value
  return d.toLocaleDateString('en-US', { month: 'short', day: 'numeric' })
}

export function timeOfDay(iso: string): string {
  const d = new Date(iso)
  if (!Number.isFinite(d.getTime())) return ''
  return d.toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit', hour12: false })
}

export function initials(name: string): string {
  return name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((part) => part[0]?.toUpperCase() ?? '')
    .join('')
}

export function truncate(text: string, max: number): string {
  if (text.length <= max) return text
  return `${text.slice(0, max - 1).trimEnd()}…`
}

export function safeLower(value: string | null | undefined): string {
  return (value ?? '').toLowerCase()
}

export function mentionsTicker(text: string, ticker: string): boolean {
  const clean = ticker.trim().toUpperCase()
  if (!clean || !text) return false
  const escaped = clean.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  return new RegExp(`(^|[^A-Z0-9])${escaped}([^A-Z0-9]|$)`).test(text.toUpperCase())
}
