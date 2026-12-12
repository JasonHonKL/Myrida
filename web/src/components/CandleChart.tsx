import { useEffect, useMemo, useRef, useState, type KeyboardEvent, type PointerEvent } from 'react'
import { useMeasure } from '../hooks'
import { shortDate } from '../format'
import type { OHLCVBar } from '../types'

interface CandleChartProps {
  bars: OHLCVBar[]
  sma: number[]
  height?: number
  formatPrice?: (value: number) => string
}

const MONO = '9px "SF Mono", "JetBrains Mono", Menlo, Consolas, monospace'
const MONO_BOLD = '700 8.5px "SF Mono", "JetBrains Mono", Menlo, Consolas, monospace'

function resizeCanvas(canvas: HTMLCanvasElement, width: number, height: number, dpr: number): void {
  const pixelWidth = Math.round(width * dpr)
  const pixelHeight = Math.round(height * dpr)
  if (canvas.width !== pixelWidth) canvas.width = pixelWidth
  if (canvas.height !== pixelHeight) canvas.height = pixelHeight
  const cssWidth = `${width}px`
  const cssHeight = `${height}px`
  if (canvas.style.width !== cssWidth) canvas.style.width = cssWidth
  if (canvas.style.height !== cssHeight) canvas.style.height = cssHeight
}

function cssColor(element: HTMLElement, name: string, fallback: string): string {
  const value = getComputedStyle(element).getPropertyValue(name).trim()
  return value || fallback
}

export function CandleChart({ bars, sma, height = 380, formatPrice = (value) => value.toFixed(2) }: CandleChartProps) {
  const [ref, size] = useMeasure<HTMLDivElement>()
  const baseRef = useRef<HTMLCanvasElement>(null)
  const overlayRef = useRef<HTMLCanvasElement>(null)
  const formatRef = useRef(formatPrice)
  const [hover, setHover] = useState<number | null>(null)

  formatRef.current = formatPrice
  const width = Math.max(320, size.width || 800)
  const dpr = typeof window !== 'undefined' ? Math.min(2, window.devicePixelRatio || 1) : 1
  const count = bars.length

  const layout = useMemo(() => {
    if (count === 0) return null
    let min = Math.min(...bars.map((bar) => bar.Low))
    let max = Math.max(...bars.map((bar) => bar.High))
    for (const value of sma) {
      if (value > 0 && Number.isFinite(value)) {
        min = Math.min(min, value)
        max = Math.max(max, value)
      }
    }
    if (min === max) {
      min -= 1
      max += 1
    }
    const domainPad = (max - min) * 0.05
    min -= domainPad
    max += domainPad

    const padding = { top: 14, right: 68, bottom: 24, left: 10 }
    const innerW = Math.max(1, width - padding.left - padding.right)
    const priceH = Math.max(60, (height - padding.top - padding.bottom) * 0.76)
    const gap = 8
    const volumeH = Math.max(24, height - padding.top - padding.bottom - priceH - gap)
    const volumeTop = padding.top + priceH + gap
    const step = innerW / count
    const bodyW = Math.max(1.1, Math.min(14, step * 0.62))
    const xFor = (index: number) => padding.left + step * (index + 0.5)
    const yFor = (value: number) =>
      padding.top + priceH - ((value - min) / (max - min)) * priceH
    const maxVolume = Math.max(...bars.map((bar) => bar.Volume), 1)
    const ticks = Array.from({ length: 5 }, (_, index) => min + ((max - min) * index) / 4)
    const xTickCount = Math.min(6, count)
    const xTicks = Array.from({ length: xTickCount }, (_, index) =>
      Math.round((index / Math.max(1, xTickCount - 1)) * (count - 1)),
    )
    return { padding, innerW, priceH, volumeH, volumeTop, step, bodyW, xFor, yFor, maxVolume, ticks, xTicks, min, max }
  }, [bars, sma, width, height, count])

  // Draw the static chart once per data/layout/theme change.
  useEffect(() => {
    const canvas = baseRef.current
    if (!canvas || !layout) return
    const draw = () => {
      const ctx = canvas.getContext('2d')
      if (!ctx) return
      resizeCanvas(canvas, width, height, dpr)
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
      ctx.clearRect(0, 0, width, height)

      const muted = cssColor(canvas, '--muted', '#7b8ca2')
      const border = cssColor(canvas, '--border', '#1b222c')
      const pos = cssColor(canvas, '--pos', '#2fdc9a')
      const neg = cssColor(canvas, '--neg', '#ff5d6c')
      const accent = cssColor(canvas, '--accent', '#ff9f1c')
      const textDim = cssColor(canvas, '--text-dim', '#97a6b9')
      const { padding, innerW, priceH, volumeH, volumeTop, bodyW, xFor, yFor, maxVolume, ticks, xTicks } = layout

      ctx.font = MONO
      ctx.textBaseline = 'middle'
      ctx.lineWidth = 1

      // Horizontal grid + right-side price axis.
      ctx.strokeStyle = border
      ctx.globalAlpha = 0.62
      for (const tick of ticks) {
        const y = yFor(tick)
        ctx.beginPath()
        ctx.moveTo(padding.left, y)
        ctx.lineTo(padding.left + innerW, y)
        ctx.stroke()
        ctx.globalAlpha = 1
        ctx.fillStyle = muted
        ctx.textAlign = 'left'
        ctx.fillText(formatRef.current(tick), padding.left + innerW + 8, y + 1)
        ctx.globalAlpha = 0.62
      }
      ctx.globalAlpha = 1

      // Candles and volume.
      for (let index = 0; index < bars.length; index += 1) {
        const bar = bars[index]
        const up = bar.Close >= bar.Open
        const color = up ? pos : neg
        const x = xFor(index)
        const openY = yFor(bar.Open)
        const closeY = yFor(bar.Close)
        const bodyTop = Math.min(openY, closeY)
        const bodyHeight = Math.max(1, Math.abs(openY - closeY))
        ctx.strokeStyle = color
        ctx.fillStyle = color
        ctx.beginPath()
        ctx.moveTo(x, yFor(bar.High))
        ctx.lineTo(x, yFor(bar.Low))
        ctx.stroke()
        ctx.fillRect(x - bodyW / 2, bodyTop, bodyW, bodyHeight)
        const volumeHeight = Math.max(0.8, (bar.Volume / maxVolume) * volumeH)
        ctx.globalAlpha = 0.3
        ctx.fillRect(x - bodyW / 2, volumeTop + (volumeH - volumeHeight), bodyW, volumeHeight)
        ctx.globalAlpha = 1
      }

      // SMA(20) overlay.
      ctx.strokeStyle = accent
      ctx.globalAlpha = 0.88
      ctx.lineWidth = 1.2
      ctx.beginPath()
      let started = false
      for (let index = 0; index < sma.length; index += 1) {
        const value = sma[index]
        if (!(value > 0) || !Number.isFinite(value)) {
          started = false
          continue
        }
        const x = xFor(index)
        const y = yFor(value)
        if (!started) {
          ctx.moveTo(x, y)
          started = true
        } else {
          ctx.lineTo(x, y)
        }
      }
      ctx.stroke()
      ctx.globalAlpha = 1
      ctx.lineWidth = 1

      // Last price marker.
      const last = bars[bars.length - 1]
      const lastY = yFor(last.Close)
      ctx.strokeStyle = textDim
      ctx.globalAlpha = 0.55
      ctx.setLineDash([2, 3])
      ctx.beginPath()
      ctx.moveTo(padding.left, lastY)
      ctx.lineTo(padding.left + innerW, lastY)
      ctx.stroke()
      ctx.setLineDash([])
      ctx.globalAlpha = 1

      const tagWidth = padding.right - 6
      const tagX = padding.left + innerW + 2
      const tagY = lastY - 7
      ctx.fillStyle = last.Close >= last.Open ? pos : neg
      ctx.beginPath()
      if (typeof ctx.roundRect === 'function') ctx.roundRect(tagX, tagY, tagWidth, 14, 2)
      else ctx.rect(tagX, tagY, tagWidth, 14)
      ctx.fill()
      ctx.fillStyle = last.Close >= last.Open ? '#06110c' : '#16070a'
      ctx.font = MONO_BOLD
      ctx.textAlign = 'center'
      ctx.fillText(formatRef.current(last.Close), tagX + tagWidth / 2, lastY + 1)
      ctx.font = MONO

      // Date axis.
      ctx.fillStyle = muted
      ctx.textBaseline = 'alphabetic'
      for (const index of xTicks) {
        const x = xFor(index)
        ctx.textAlign = index === 0 ? 'start' : index === count - 1 ? 'end' : 'center'
        ctx.fillText(shortDate(bars[index].Date), x, height - 6)
      }
      ctx.textBaseline = 'middle'
      ctx.textAlign = 'left'
    }

    draw()
    const observer = new MutationObserver(draw)
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] })
    return () => observer.disconnect()
  }, [layout, width, height, dpr])

  // Crosshair lives on a separate canvas so mouse movement never redraws 1,000 candles.
  useEffect(() => {
    const canvas = overlayRef.current
    if (!canvas || !layout) return
    const draw = () => {
      const ctx = canvas.getContext('2d')
      if (!ctx) return
      resizeCanvas(canvas, width, height, dpr)
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
      ctx.clearRect(0, 0, width, height)
      if (hover === null || !bars[hover]) return
      const { padding, innerW, volumeTop, volumeH, xFor, yFor } = layout
      const accent = cssColor(canvas, '--accent', '#ff9f1c')
      const muted = cssColor(canvas, '--muted', '#7b8ca2')
      ctx.strokeStyle = accent
      ctx.globalAlpha = 0.8
      ctx.setLineDash([3, 3])
      ctx.beginPath()
      ctx.moveTo(xFor(hover), padding.top)
      ctx.lineTo(xFor(hover), volumeTop + volumeH)
      ctx.stroke()
      ctx.strokeStyle = muted
      ctx.globalAlpha = 0.55
      ctx.beginPath()
      ctx.moveTo(padding.left, yFor(bars[hover].Close))
      ctx.lineTo(padding.left + innerW, yFor(bars[hover].Close))
      ctx.stroke()
      ctx.setLineDash([])
      ctx.globalAlpha = 1
    }
    draw()
    const observer = new MutationObserver(draw)
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] })
    return () => observer.disconnect()
  }, [layout, width, height, dpr, hover, bars])

  if (count === 0) {
    return (
      <div ref={ref} className="chart-empty" style={{ height }}>
        Waiting for OHLCV history…
      </div>
    )
  }

  const handleMove = (event: PointerEvent<HTMLDivElement>) => {
    const rect = event.currentTarget.getBoundingClientRect()
    const ratio = (event.clientX - rect.left) / Math.max(1, rect.width)
    setHover(Math.max(0, Math.min(count - 1, Math.floor(ratio * count))))
  }

  const handleKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
      event.preventDefault()
      setHover((current) => {
        const base = current ?? count - 1
        return Math.max(0, Math.min(count - 1, base + (event.key === 'ArrowRight' ? 1 : -1)))
      })
    } else if (event.key === 'Home') {
      event.preventDefault()
      setHover(0)
    } else if (event.key === 'End') {
      event.preventDefault()
      setHover(count - 1)
    } else if (event.key === 'Escape') {
      setHover(null)
    }
  }

  const hoverBar = hover !== null ? bars[hover] : null
  const tooltipLeft = layout && hover !== null ? layout.xFor(hover) : 0

  return (
    <div
      ref={ref}
      className="candle-chart"
      style={{ height }}
      onPointerMove={handleMove}
      onPointerDown={handleMove}
      onPointerLeave={() => setHover(null)}
      onFocus={() => setHover((current) => current ?? count - 1)}
      onBlur={() => setHover(null)}
      onKeyDown={handleKeyDown}
      tabIndex={0}
      role="img"
      aria-label={`${count} bar candlestick chart. Latest close ${formatPrice(bars[count - 1].Close)}. Use left and right arrow keys to inspect bars.`}
    >
      <canvas ref={baseRef} className="candle-canvas" aria-hidden="true" />
      <canvas ref={overlayRef} className="candle-canvas candle-canvas-overlay" aria-hidden="true" />

      {hoverBar && (
        <div
          className="candle-tooltip"
          style={{ left: Math.min(Math.max(tooltipLeft, 110), width - 110), top: 8 }}
          aria-hidden="true"
        >
          <div className="chart-tooltip-date">{shortDate(hoverBar.Date)}</div>
          <div className="candle-tooltip-grid">
            <span>O</span>
            <b>{formatPrice(hoverBar.Open)}</b>
            <span>H</span>
            <b>{formatPrice(hoverBar.High)}</b>
            <span>L</span>
            <b>{formatPrice(hoverBar.Low)}</b>
            <span>C</span>
            <b className={`tone-${hoverBar.Close >= hoverBar.Open ? 'pos' : 'neg'}`}>{formatPrice(hoverBar.Close)}</b>
            <span>V</span>
            <b>{(hoverBar.Volume / 1e6).toFixed(2)}M</b>
          </div>
        </div>
      )}
    </div>
  )
}
