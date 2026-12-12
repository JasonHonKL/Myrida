import type { ReactNode } from 'react'
import { Icon, type IconName } from './Icons'
import { tone, type Tone } from '../format'

interface PanelProps {
  title?: string
  code?: string
  subtitle?: string
  actions?: ReactNode
  children: ReactNode
  className?: string
  flush?: boolean
  id?: string
}

export function Panel({ title, code, subtitle, actions, children, className = '', flush = false, id }: PanelProps) {  return (
    <section id={id} className={`panel ${className}`.trim()}>
      {(title || code || actions) && (
        <header className="panel-head">
          <div className="panel-heading">
            {code && <span className="panel-code">{code}</span>}
            {title && <h2 className="panel-title">{title}</h2>}
            {subtitle && <span className="panel-subtitle">{subtitle}</span>}
          </div>
          {actions && <div className="panel-actions">{actions}</div>}
        </header>
      )}
      <div className={flush ? 'panel-body flush' : 'panel-body'}>{children}</div>
    </section>
  )
}

export function Badge({
  children,
  tone: badgeTone = 'flat',
  dot = false,
  className = '',
}: {
  children: ReactNode
  tone?: Tone | 'accent' | 'info' | 'warn'
  dot?: boolean
  className?: string
}) {
  return (
    <span className={`badge badge-${badgeTone} ${className}`.trim()}>
      {dot && <span className="badge-dot" />}
      {children}
    </span>
  )
}

export function Kpi({
  label,
  value,
  sub,
  tone: valueTone = 'flat',
  icon,
  hint,
  compact = false,
  className = '',
}: {
  label: string
  value: ReactNode
  sub?: ReactNode
  tone?: Tone
  icon?: IconName
  hint?: string
  compact?: boolean
  className?: string
}) {
  return (
    <div className={`kpi ${compact ? 'kpi-compact' : ''} ${className}`.trim()} title={hint}>
      <div className="kpi-label">
        {icon && <Icon name={icon} size={13} />}
        <span>{label}</span>
      </div>
      <div className={`kpi-value ${valueTone}`}>{value}</div>
      {sub !== undefined && <div className="kpi-sub">{sub}</div>}
    </div>
  )
}

export function BlockSparkline({ blocks, tone: valueTone = 'flat' }: { blocks: string; tone?: Tone }) {
  if (!blocks) return <span className="spark-empty">—</span>
  return <span className={`block-spark ${valueTone}`}>{blocks}</span>
}

export function LineSparkline({
  values,
  tone: valueTone = 'flat',
  width = 96,
  height = 26,
}: {
  values: number[]
  tone?: Tone
  width?: number
  height?: number
}) {
  if (values.length < 2) return <span className="spark-empty">—</span>
  const min = Math.min(...values)
  const max = Math.max(...values)
  const span = max - min || 1
  const pad = 2
  const points = values
    .map((value, index) => {
      const x = pad + (index / (values.length - 1)) * (width - pad * 2)
      const y = height - pad - ((value - min) / span) * (height - pad * 2)
      return `${x.toFixed(2)},${y.toFixed(2)}`
    })
    .join(' ')
  return (
    <svg
      className={`line-spark ${valueTone}`}
      width={width}
      height={height}
      viewBox={`0 0 ${width} ${height}`}
      role="img"
      aria-label="sparkline"
    >
      <polyline points={points} fill="none" stroke="currentColor" strokeWidth="1.4" vectorEffect="non-scaling-stroke" />
    </svg>
  )
}

export function ScoreBar({ value, tone: valueTone }: { value: number; tone?: Tone }) {
  const clamped = Math.max(0, Math.min(100, value))
  return (
    <span className={`score-bar tone-${valueTone ?? (clamped >= 67 ? 'pos' : clamped <= 45 ? 'neg' : 'flat')}`}>
      <span className="score-bar-fill" style={{ width: `${clamped}%` }} />
      <span className="score-bar-value">{Math.round(value)}</span>
    </span>
  )
}

export function EmptyState({
  icon = 'info',
  title,
  body,
  action,
}: {
  icon?: IconName
  title: string
  body?: string
  action?: ReactNode
}) {
  return (
    <div className="empty-state">
      <span className="empty-icon">
        <Icon name={icon} size={26} />
      </span>
      <div className="empty-title">{title}</div>
      {body && <p className="empty-body">{body}</p>}
      {action && <div className="empty-action">{action}</div>}
    </div>
  )
}

export function StatRow({ label, value, tone: valueTone }: { label: string; value: ReactNode; tone?: Tone }) {
  return (
    <div className="stat-row">
      <span className="stat-label">{label}</span>
      <span className={`stat-value ${valueTone ? `tone-${valueTone}` : ''}`}>{value}</span>
    </div>
  )
}

export function Segmented<T extends string>({
  options,
  value,
  onChange,
  size = 'md',
  ariaLabel,
}: {
  options: { value: T; label: string }[]
  value: T
  onChange: (value: T) => void
  size?: 'sm' | 'md'
  ariaLabel?: string
}) {
  return (
    <div className={`segmented segmented-${size}`} role="group" aria-label={ariaLabel}>
      {options.map((option) => (
        <button
          key={option.value}
          type="button"
          className={`segmented-item ${option.value === value ? 'active' : ''}`}
          onClick={() => onChange(option.value)}
        >
          {option.label}
        </button>
      ))}
    </div>
  )
}

export function Delta({
  value,
  suffix = '%',
  signed = true,
  digits = 2,
  moneyValue,
  currency = 'USD',
}: {
  value: number
  suffix?: string
  signed?: boolean
  digits?: number
  moneyValue?: boolean
  currency?: string
}) {
  const valueTone = tone(value)
  const sign = value > 0 && signed ? '+' : ''
  const body = moneyValue
    ? `${sign}${Math.abs(value).toLocaleString('en-US', {
        style: 'currency',
        currency,
        minimumFractionDigits: 2,
        maximumFractionDigits: 2,
      })}`
    : `${sign}${Math.abs(value).toFixed(digits)}${suffix}`
  const final = value < 0 ? `-${body.replace(/^[-+]/, '')}` : body
  return <span className={`delta tone-${valueTone}`}>{final}</span>
}

export function ViewHeader({
  code,
  title,
  subtitle,
  actions,
  live,
}: {
  code: string
  title: string
  subtitle?: string
  actions?: ReactNode
  live?: ReactNode
}) {
  return (
    <header className="view-head">
      <div className="view-head-main">
        <span className="view-code">{code}</span>
        <div>
          <h1>{title}</h1>
          {subtitle && <p>{subtitle}</p>}
        </div>
      </div>
      <div className="view-head-actions">
        {live}
        {actions}
      </div>
    </header>
  )
}
