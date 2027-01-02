import { formatUnit } from './format'
import type { Unit } from './series'

export interface Point {
  x: number
  y: number
}

export interface WindowStats {
  current: number | null
  min: number | null
  avg: number | null
  peak: number | null
}

const BINARY_STEPS = [0, 1, 2, 3, 4, 5].flatMap((e) =>
  [1, 2, 4, 5, 8, 10, 16, 20, 25, 32, 50, 64, 100, 128, 200, 256, 512].map((m) => m * 1024 ** e),
)

export function niceTicks(unit: Unit, min: number, max: number, target = 4): { min: number; max: number; ticks: number[] } {
  if (unit === 'pct') {
    const ticks = target <= 3 ? [0, 50, 100] : [0, 25, 50, 75, 100]
    return { min: 0, max: 100, ticks }
  }

  const span = Math.max(max - min, unit === 'bytes' || unit === 'bps' ? 1024 : 1)
  const rawStep = span / Math.max(target, 2)

  let step: number
  if (unit === 'bytes' || unit === 'bps') {
    step = BINARY_STEPS.find((s) => s >= rawStep) ?? rawStep
  } else {
    const mag = 10 ** Math.floor(Math.log10(rawStep))
    const norm = rawStep / mag
    const nice = norm <= 1 ? 1 : norm <= 2 ? 2 : norm <= 5 ? 5 : 10
    step = nice * mag
    if (unit === 'count') step = Math.max(1, Math.ceil(step))
  }

  const lo = min < 0 ? Math.floor(min / step) * step : 0
  const hi = Math.max(lo + step, Math.ceil(max / step) * step)
  const ticks: number[] = []
  for (let v = lo; v <= hi + step * 0.001; v += step) {
    ticks.push(Math.abs(v) < step * 1e-6 ? 0 : v)
    if (ticks.length > 8) break
  }
  return { min: lo, max: hi, ticks }
}

export function niceTimeTicks(xMin: number, xMax: number, plotWidth: number): number[] {
  const span = Math.max(1, xMax - xMin)
  const maxTicks = Math.max(2, Math.floor(plotWidth / 82))
  const candidates = [
    15, 30, 60, 120, 180, 300, 600, 900, 1800, 3600, 7200, 14400, 21600, 43200, 86400, 172800,
  ]
  const step = candidates.find((c) => span / c <= maxTicks) ?? Math.ceil(span / maxTicks)

  if (step >= 86400) {
    const out: number[] = []
    const d = new Date(xMin * 1000)
    d.setHours(0, 0, 0, 0)
    let t = Math.floor(d.getTime() / 1000)
    if (t < xMin) t += 86400
    while (t <= xMax) {
      out.push(t)
      t += step
    }
    return out
  }

  const first = Math.ceil(xMin / step) * step
  const out: number[] = []
  for (let t = first; t <= xMax; t += step) out.push(t)
  return out
}

export function formatTimeTick(ts: number, spanSec: number): string {
  const d = new Date(ts * 1000)
  if (spanSec > 36 * 3600) {
    return d.toLocaleDateString([], { month: 'short', day: 'numeric' })
  }
  if (spanSec <= 300) {
    return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false })
  }
  return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hour12: false })
}

export function formatTooltipTime(ts: number, spanSec: number): string {
  const d = new Date(ts * 1000)
  if (spanSec > 24 * 3600) {
    return d.toLocaleString([], {
      month: 'short',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
      hour12: false,
    })
  }
  return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false })
}

export function nearestIndex(ts: number[], target: number): number {
  const n = ts.length
  if (n === 0) return -1
  let lo = 0
  let hi = n - 1
  while (lo < hi) {
    const mid = (lo + hi) >> 1
    if (ts[mid] < target) lo = mid + 1
    else hi = mid
  }
  if (lo > 0 && Math.abs(ts[lo - 1] - target) <= Math.abs(ts[lo] - target)) return lo - 1
  return lo
}

export function traceMonotone(ctx: CanvasRenderingContext2D, pts: Point[], moveFirst = true) {
  const n = pts.length
  if (n === 0) return
  if (moveFirst) ctx.moveTo(pts[0].x, pts[0].y)
  else ctx.lineTo(pts[0].x, pts[0].y)

  if (n === 1) return
  if (n === 2) {
    ctx.lineTo(pts[1].x, pts[1].y)
    return
  }

  const dx = new Array<number>(n - 1)
  const slope = new Array<number>(n - 1)
  for (let i = 0; i < n - 1; i++) {
    dx[i] = Math.max(0.0001, pts[i + 1].x - pts[i].x)
    slope[i] = (pts[i + 1].y - pts[i].y) / dx[i]
  }

  const m = new Array<number>(n)
  m[0] = slope[0]
  m[n - 1] = slope[n - 2]
  for (let i = 1; i < n - 1; i++) {
    if (slope[i - 1] * slope[i] <= 0) {
      m[i] = 0
    } else {
      const w1 = 2 * dx[i] + dx[i - 1]
      const w2 = dx[i] + 2 * dx[i - 1]
      m[i] = (w1 + w2) / (w1 / slope[i - 1] + w2 / slope[i])
    }
  }

  for (let i = 0; i < n - 1; i++) {
    const s = slope[i]
    if (Math.abs(s) < 1e-6) {
      m[i] = 0
      m[i + 1] = 0
    } else {
      const a = m[i] / s
      const b = m[i + 1] / s
      const h = Math.hypot(a, b)
      if (h > 3) {
        const t = 3 / h
        m[i] = t * a * s
        m[i + 1] = t * b * s
      }
    }
  }

  for (let i = 0; i < n - 1; i++) {
    const d = dx[i] / 3
    ctx.bezierCurveTo(
      pts[i].x + d,
      pts[i].y + m[i] * d,
      pts[i + 1].x - d,
      pts[i + 1].y - m[i + 1] * d,
      pts[i + 1].x,
      pts[i + 1].y,
    )
  }
}

export function windowStats(
  ts: number[],
  vals: (number | null)[],
  peaks: (number | null)[] | null,
  xMin: number,
  xMax: number,
): WindowStats {
  let min = Infinity
  let max = -Infinity
  let sum = 0
  let count = 0
  let current: number | null = null

  for (let i = 0; i < ts.length; i++) {
    const t = ts[i]
    if (t < xMin || t > xMax) continue
    const v = vals[i]
    if (v === null || v === undefined || Number.isNaN(v)) continue
    current = v
    sum += v
    count++
    if (v < min) min = v
    const p = peaks?.[i]
    const hi = p !== null && p !== undefined && !Number.isNaN(p) ? Math.max(v, p) : v
    if (hi > max) max = hi
  }

  if (count === 0) return { current: null, min: null, avg: null, peak: null }
  return { current, min, avg: sum / count, peak: max }
}

export function formatAxisLabel(unit: Unit, v: number): string {
  if (v === 0) {
    if (unit === 'pct') return '0%'
    if (unit === 'celsius') return '0°C'
    if (unit === 'watts') return '0 W'
    return '0'
  }
  return formatUnit(unit, v)
}
