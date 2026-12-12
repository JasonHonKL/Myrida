import { useId, useMemo, useState, type PointerEvent } from 'react'
import { useMeasure } from '../hooks'
import { monthDay, num, shortDate, tone } from '../format'

export interface ChartSeries {
  key: string
  label: string
  color: string
  values: number[]
  area?: boolean
  dashed?: boolean
}

interface LineChartProps {
  labels: string[]
  series: ChartSeries[]
  height?: number
  formatValue?: (value: number) => string
  formatAxis?: (value: number) => string
  includeZero?: boolean
  className?: string
  emptyLabel?: string
}

export function LineChart({
  labels,
  series,
  height = 260,
  formatValue = (value) => value.toFixed(2),
  formatAxis,
  includeZero = false,
  className = '',
  emptyLabel = 'No series data',
}: LineChartProps) {
  const [ref, size] = useMeasure<HTMLDivElement>()
  const gradientId = useId().replace(/:/g, '')
  const [hover, setHover] = useState<number | null>(null)
  const width = Math.max(320, size.width || 720)
  const padding = { top: 16, right: 64, bottom: 26, left: 12 }
  const innerW = Math.max(1, width - padding.left - padding.right)
  const innerH = Math.max(1, height - padding.top - padding.bottom)

  const visible = series.filter((item) => item.values.length > 0)
  const count = Math.max(0, ...visible.map((item) => item.values.length))

  const domain = useMemo(() => {
    const all = visible.flatMap((item) => item.values).filter((value) => Number.isFinite(value))
    if (includeZero) all.push(0)
    if (all.length === 0) return { min: 0, max: 1 }
    let min = Math.min(...all)
    let max = Math.max(...all)
    if (min === max) {
      min -= Math.abs(min) * 0.01 + 1
      max += Math.abs(max) * 0.01 + 1
    }
    const pad = (max - min) * 0.08
    return { min: min - pad, max: max + pad }
  }, [visible, includeZero])

  const xFor = (index: number) => padding.left + (count <= 1 ? innerW / 2 : (index / (count - 1)) * innerW)
  const yFor = (value: number) =>
    padding.top + innerH - ((value - domain.min) / (domain.max - domain.min)) * innerH

  const ticks = useMemo(() => {
    const out: number[] = []
    for (let i = 0; i <= 4; i += 1) out.push(domain.min + ((domain.max - domain.min) * i) / 4)
    return out
  }, [domain])

  const xTickIndices = useMemo(() => {
    if (count <= 1) return [0]
    const desired = Math.min(5, count)
    return Array.from({ length: desired }, (_, index) =>
      Math.round((index / (desired - 1)) * (count - 1)),
    )
  }, [count])

  if (visible.length === 0) {
    return (
      <div ref={ref} className={`chart-empty ${className}`.trim()} style={{ height }}>
        {emptyLabel}
      </div>
    )
  }

  const handleMove = (event: PointerEvent<SVGRectElement>) => {
    const rect = event.currentTarget.getBoundingClientRect()
    const ratio = (event.clientX - rect.left) / Math.max(1, rect.width)
    const index = Math.round(ratio * (count - 1))
    setHover(Math.max(0, Math.min(count - 1, index)))
  }

  const hoverIndex = hover !== null && hover < count ? hover : null
  const tooltipLeft = hoverIndex !== null ? Math.min(Math.max(xFor(hoverIndex), 90), width - 90) : 0
  const axisFormatter = formatAxis ?? formatValue

  return (
    <div ref={ref} className={`line-chart ${className}`.trim()} style={{ height }}>
      <svg width={width} height={height} role="img" aria-label="line chart">
        <defs>
          {visible.map((item, index) => (
            <linearGradient key={item.key} id={`${gradientId}-${index}`} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor={item.color} stopOpacity="0.3" />
              <stop offset="100%" stopColor={item.color} stopOpacity="0" />
            </linearGradient>
          ))}
        </defs>

        {ticks.map((tickValue) => (
          <g key={tickValue}>
            <line
              x1={padding.left}
              x2={padding.left + innerW}
              y1={yFor(tickValue)}
              y2={yFor(tickValue)}
              className="chart-grid"
            />
            <text x={padding.left + innerW + 8} y={yFor(tickValue) + 3} className="chart-axis-label">
              {axisFormatter(tickValue)}
            </text>
          </g>
        ))}

        {visible.map((item, index) => {
          const finite = item.values
            .map((value, pointIndex) => ({ value, pointIndex }))
            .filter((point) => Number.isFinite(point.value))
          const points = finite
            .map((point) => `${xFor(point.pointIndex).toFixed(2)},${yFor(point.value).toFixed(2)}`)
            .join(' ')
          const areaPoints = finite.length
            ? `${xFor(finite[0].pointIndex)},${padding.top + innerH} ${points} ${xFor(
                finite[finite.length - 1].pointIndex,
              )},${padding.top + innerH}`
            : ''
          return (
            <g key={item.key}>
              {item.area && areaPoints && <polygon points={areaPoints} fill={`url(#${gradientId}-${index})`} />}
              <polyline
                points={points}
                fill="none"
                stroke={item.color}
                strokeWidth="1.65"
                strokeDasharray={item.dashed ? '4 3' : undefined}
                vectorEffect="non-scaling-stroke"
              />
            </g>
          )
        })}

        {xTickIndices.map((index) => (
          <text
            key={index}
            x={xFor(index)}
            y={height - 8}
            textAnchor={index === 0 ? 'start' : index === count - 1 ? 'end' : 'middle'}
            className="chart-axis-label"
          >
            {labels[index] ? shortDate(labels[index]) : ''}
          </text>
        ))}

        {hoverIndex !== null && (
          <g>
            <line
              x1={xFor(hoverIndex)}
              x2={xFor(hoverIndex)}
              y1={padding.top}
              y2={padding.top + innerH}
              className="chart-crosshair"
            />
            {visible.map((item) =>
              Number.isFinite(item.values[hoverIndex]) ? (
                <circle
                  key={item.key}
                  cx={xFor(hoverIndex)}
                  cy={yFor(item.values[hoverIndex])}
                  r="3"
                  fill={item.color}
                  stroke="var(--bg)"
                  strokeWidth="1.5"
                />
              ) : null,
            )}
          </g>
        )}

        <rect
          x={padding.left}
          y={padding.top}
          width={innerW}
          height={innerH}
          fill="transparent"
          onPointerMove={handleMove}
          onPointerDown={handleMove}
          onPointerLeave={() => setHover(null)}
        />
      </svg>

      {hoverIndex !== null && (
        <div className="chart-tooltip" style={{ left: tooltipLeft, top: 8 }}>
          <div className="chart-tooltip-date">{labels[hoverIndex] ? shortDate(labels[hoverIndex]) : ''}</div>
          {visible.map((item) => (
            <div key={item.key} className="chart-tooltip-row">
              <span className="chart-tooltip-key" style={{ background: item.color }} />
              <span className="chart-tooltip-label">{item.label}</span>
              <span className="chart-tooltip-value">
                {Number.isFinite(item.values[hoverIndex]) ? formatValue(item.values[hoverIndex]) : '—'}
              </span>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}

export function AllocationBar({
  items,
  height = 10,
}: {
  items: { label: string; value: number; color: string }[]
  height?: number
}) {
  const total = items.reduce((sum, item) => sum + Math.max(0, item.value), 0) || 1
  return (
    <div className="allocation-bar" style={{ height }}>
      {items.map((item) => (
        <span
          key={item.label}
          className="allocation-segment"
          style={{ width: `${(Math.max(0, item.value) / total) * 100}%`, background: item.color }}
          title={`${item.label} · ${((item.value / total) * 100).toFixed(1)}%`}
        />
      ))}
    </div>
  )
}

export function ReturnLadder({
  items,
  maxAbs,
}: {
  items: { label: string; value: number; available?: boolean }[]
  maxAbs?: number
}) {
  const bound = maxAbs ?? Math.max(1, ...items.map((item) => Math.abs(item.value)))
  return (
    <div className="return-ladder">
      {items.map((item) => {
        const valueTone = tone(item.value)
        const width = Math.min(100, (Math.abs(item.value) / bound) * 50)
        return (
          <div key={item.label} className="ladder-row">
            <span className="ladder-label">{item.label}</span>
            <span className="ladder-track">
              <span className="ladder-zero" />
              <span
                className={`ladder-fill tone-${valueTone}`}
                style={{ width: `${width}%`, left: item.value >= 0 ? '50%' : `${50 - width}%` }}
              />
            </span>
            <span className={`ladder-value tone-${valueTone}`}>
              {item.available === false ? '—' : `${item.value >= 0 ? '+' : ''}${item.value.toFixed(1)}%`}
            </span>
          </div>
        )
      })}
    </div>
  )
}

export function Gauge({
  value,
  label,
  lowLabel = '0',
  highLabel = '100',
  bands = [30, 70],
}: {
  value: number
  label?: string
  lowLabel?: string
  highLabel?: string
  bands?: [number, number]
}) {
  const clamped = Math.max(0, Math.min(100, value))
  return (
    <div className="gauge">
      <div className="gauge-head">
        <span className="gauge-label">{label}</span>
        <span className="gauge-value">{clamped.toFixed(0)}</span>
      </div>
      <div className="gauge-track">
        <span className="gauge-band" style={{ left: `${bands[0]}%`, width: `${bands[1] - bands[0]}%` }} />
        <span className="gauge-marker" style={{ left: `${clamped}%` }} />
      </div>
      <div className="gauge-foot">
        <span>{lowLabel}</span>
        <span>{highLabel}</span>
      </div>
    </div>
  )
}

export function MiniBars({ values, max }: { values: number[]; max?: number }) {
  const bound = max ?? Math.max(1, ...values.map((value) => Math.abs(value)))
  return (
    <span className="mini-bars">
      {values.map((value, index) => (
        <span
          key={index}
          className={`mini-bar tone-${tone(value)}`}
          style={{ height: `${Math.max(8, (Math.abs(value) / bound) * 100)}%` }}
        />
      ))}
    </span>
  )
}

export function formatChartDate(value: string): string {
  return monthDay(value)
}

export function toNumbers(values: (string | number)[]): number[] {
  return values.map((value) => num(value))
}
