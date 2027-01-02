<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  formatAxisLabel,
  formatTimeTick,
  formatTooltipTime,
  nearestIndex,
  niceTicks,
  niceTimeTicks,
  traceMonotone,
  windowStats,
  type Point,
} from '../lib/chartMath'
import { formatUnit } from '../lib/format'
import { alignSeries, type ChartSpec } from '../lib/series'

const props = withDefaults(
  defineProps<{
    spec: ChartSpec
    data: Record<string, number[][]>
    step: number
    band: boolean
    range: [number, number]
    hoverTs?: number | null
    height?: number
    ceiling?: number
    ceilingLabel?: string
    colors?: string[]
    dashedSeries?: number[]
    dualStats?: boolean
    hideFooter?: boolean
  }>(),
  {
    hoverTs: null,
    height: 184,
    dualStats: false,
    hideFooter: false,
  },
)

const emit = defineEmits<{
  'update:hoverTs': [ts: number | null]
  zoomChange: [zoomed: boolean]
}>()

const wrapEl = ref<HTMLDivElement>()
const canvasEl = ref<HTMLCanvasElement>()
const width = ref(480)
const zoom = ref<[number, number] | null>(null)
const hidden = ref<Set<number>>(new Set())
const pointerInside = ref(false)
const pointerX = ref(0)
const pointerY = ref(0)
const dragging = ref(false)
const dragStartX = ref(0)
const dragNowX = ref(0)
const themeTick = ref(0)

let resizeObs: ResizeObserver | null = null
let themeObs: MutationObserver | null = null
let rafId = 0

const DEFAULT_PALETTE = ['--cpu', '--ram', '--gpu', '--c4', '--c5', '--c6']

function css(varName: string): string {
  return getComputedStyle(document.documentElement).getPropertyValue(varName).trim()
}

function seriesColor(i: number): string {
  const token = props.colors?.[i] ?? DEFAULT_PALETTE[i % DEFAULT_PALETTE.length]
  return token.startsWith('--') ? css(token) : token
}

function isDashed(i: number): boolean {
  return Boolean(props.dashedSeries?.includes(i))
}

function hexAlpha(color: string, alpha: number): string {
  if (color.startsWith('#') && (color.length === 7 || color.length === 4)) {
    const full =
      color.length === 4
        ? `#${color[1]}${color[1]}${color[2]}${color[2]}${color[3]}${color[3]}`
        : color
    const r = parseInt(full.slice(1, 3), 16)
    const g = parseInt(full.slice(3, 5), 16)
    const b = parseInt(full.slice(5, 7), 16)
    return `rgba(${r}, ${g}, ${b}, ${alpha})`
  }
  return color
}

const aligned = computed(() => {
  const keys = props.spec.series.map((s) => s.key)
  const raw = alignSeries(props.data, keys, props.step, props.band)
  const ts = raw[0] as number[]
  const series = props.spec.series.map((s, i) => {
    const base = props.band ? 1 + i * 2 : 1 + i
    return {
      key: s.key,
      label: s.label,
      vals: (raw[base] ?? []) as (number | null)[],
      peaks: props.band ? ((raw[base + 1] ?? []) as (number | null)[]) : null,
    }
  })
  return { ts, series }
})

const viewRange = computed<[number, number]>(() => zoom.value ?? props.range)

const pad = computed(() => ({
  top: 10,
  right: 58,
  bottom: 22,
  left: 6,
}))

const plotW = computed(() => Math.max(40, width.value - pad.value.left - pad.value.right))
const plotH = computed(() => Math.max(40, props.height - pad.value.top - pad.value.bottom))

function xFor(ts: number): number {
  const [xMin, xMax] = viewRange.value
  const span = Math.max(1, xMax - xMin)
  return pad.value.left + ((ts - xMin) / span) * plotW.value
}

function tsFor(px: number): number {
  const [xMin, xMax] = viewRange.value
  const frac = Math.max(0, Math.min(1, (px - pad.value.left) / plotW.value))
  return xMin + frac * (xMax - xMin)
}

const yBounds = computed(() => {
  const { ts, series } = aligned.value
  const [xMin, xMax] = viewRange.value
  let lo = Infinity
  let hi = -Infinity

  series.forEach((s, idx) => {
    if (hidden.value.has(idx)) return
    for (let i = 0; i < ts.length; i++) {
      if (ts[i] < xMin || ts[i] > xMax) continue
      const v = s.vals[i]
      if (v !== null && v !== undefined) {
        if (v < lo) lo = v
        if (v > hi) hi = v
      }
      const p = s.peaks?.[i]
      if (p !== null && p !== undefined) {
        if (p < lo) lo = p
        if (p > hi) hi = p
      }
    }
  })

  if (!Number.isFinite(hi)) {
    lo = 0
    hi = 0
  }

  if (props.ceiling && props.ceiling > 0) {
    const top = Math.max(props.ceiling, hi)
    const ticks = [0, top * 0.5, top]
    return { min: 0, max: top, ticks }
  }

  const maxWithHeadroom = props.spec.unit === 'pct' ? 100 : hi * 1.15
  return niceTicks(props.spec.unit, lo < 0 ? lo * 1.15 : 0, maxWithHeadroom, props.height < 150 ? 2 : 4)
})

function yFor(v: number): number {
  const { min, max } = yBounds.value
  const span = Math.max(1e-6, max - min)
  const frac = (v - min) / span
  return pad.value.top + plotH.value * (1 - frac)
}

const footerStats = computed(() => {
  const { ts, series } = aligned.value
  const [xMin, xMax] = viewRange.value
  if (props.dualStats && series.length >= 2) {
    const s0 = windowStats(ts, series[0].vals, series[0].peaks, xMin, xMax)
    const s1 = windowStats(ts, series[1].vals, series[1].peaks, xMin, xMax)
    return {
      dual: true as const,
      aLabel: series[0].label,
      bLabel: series[1].label,
      aAvg: s0.avg,
      aPeak: s0.peak,
      bAvg: s1.avg,
      bPeak: s1.peak,
    }
  }
  const primaryIdx = series.findIndex((_, i) => !hidden.value.has(i))
  const s = series[primaryIdx >= 0 ? primaryIdx : 0]
  if (!s) return null
  const st = windowStats(ts, s.vals, s.peaks, xMin, xMax)
  return { dual: false as const, ...st }
})

const activeHoverIndex = computed(() => {
  const t = props.hoverTs
  if (t === null || t === undefined) return -1
  const [xMin, xMax] = viewRange.value
  if (t < xMin - props.step * 2 || t > xMax + props.step * 2) return -1
  const idx = nearestIndex(aligned.value.ts, t)
  if (idx < 0) return -1
  const dist = Math.abs(aligned.value.ts[idx] - t)
  return dist <= Math.max(props.step * 3, (xMax - xMin) * 0.04) ? idx : -1
})

const tooltipData = computed(() => {
  if (!pointerInside.value || dragging.value) return null
  const idx = activeHoverIndex.value
  if (idx < 0) return null
  const ts = aligned.value.ts[idx]
  const [xMin, xMax] = viewRange.value
  const items = aligned.value.series
    .map((s, i) => ({
      idx: i,
      label: s.label,
      color: seriesColor(i),
      dashed: isDashed(i),
      val: s.vals[idx],
      peak: s.peaks?.[idx] ?? null,
    }))
    .filter((it) => !hidden.value.has(it.idx))
  if (!items.length) return null
  return {
    time: formatTooltipTime(ts, xMax - xMin),
    x: xFor(ts),
    items,
  }
})

const tooltipStyle = computed(() => {
  if (!tooltipData.value) return {}
  const flip = tooltipData.value.x > width.value * 0.58
  const left = flip ? Math.max(8, tooltipData.value.x - 14) : Math.min(width.value - 8, tooltipData.value.x + 14)
  return {
    left: `${left}px`,
    top: `${Math.max(8, Math.min(props.height - 92, pointerY.value - 24))}px`,
    transform: flip ? 'translateX(-100%)' : 'none',
  }
})

const dragLabel = computed(() => {
  if (!dragging.value) return ''
  const t0 = tsFor(Math.min(dragStartX.value, dragNowX.value))
  const t1 = tsFor(Math.max(dragStartX.value, dragNowX.value))
  const span = viewRange.value[1] - viewRange.value[0]
  return `${formatTooltipTime(t0, span)} – ${formatTooltipTime(t1, span)}`
})

function toggleSeries(i: number) {
  const next = new Set(hidden.value)
  if (next.has(i)) {
    next.delete(i)
  } else if (next.size < props.spec.series.length - 1) {
    next.add(i)
  }
  hidden.value = next
}

function resetZoom() {
  if (!zoom.value) return
  zoom.value = null
  emit('zoomChange', false)
}

function draw() {
  const canvas = canvasEl.value
  if (!canvas || document.hidden) return
  const ctx = canvas.getContext('2d')
  if (!ctx) return

  const w = width.value
  const h = props.height
  const dpr = window.devicePixelRatio || 1
  const pw = Math.round(w * dpr)
  const ph = Math.round(h * dpr)
  if (canvas.width !== pw || canvas.height !== ph) {
    canvas.width = pw
    canvas.height = ph
  }
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
  ctx.clearRect(0, 0, w, h)

  const { top, left } = pad.value
  const pW = plotW.value
  const pH = plotH.value
  const [xMin, xMax] = viewRange.value
  const spanSec = Math.max(1, xMax - xMin)

  const lineColor = css('--line')
  const strongLine = css('--line-strong')
  const mutedColor = css('--muted')
  const faintColor = css('--faint')
  const panelColor = css('--panel')
  const warnColor = css('--warn')
  const focusColor = css('--focus')
  const font = '11px ui-sans-serif, system-ui, -apple-system, sans-serif'

  ctx.font = font
  ctx.textBaseline = 'middle'

  const yb = yBounds.value

  ctx.save()
  ctx.lineWidth = 1
  for (const tv of yb.ticks) {
    const y = yFor(tv)
    if (y < top - 2 || y > top + pH + 2) continue
    ctx.beginPath()
    if (tv === 0) {
      ctx.setLineDash([])
      ctx.strokeStyle = strongLine
    } else {
      ctx.setLineDash([2, 3])
      ctx.strokeStyle = lineColor
    }
    const ry = Math.round(y) + 0.5
    ctx.moveTo(left, ry)
    ctx.lineTo(left + pW, ry)
    ctx.stroke()

    ctx.fillStyle = tv === 0 ? mutedColor : faintColor
    ctx.textAlign = 'right'
    const label = formatAxisLabel(props.spec.unit, tv)
    ctx.fillText(label, w - 4, Math.max(top + 5, Math.min(top + pH - 4, y)))
  }
  ctx.restore()

  if (props.spec.unit === 'pct') {
    const y80 = Math.round(yFor(80)) + 0.5
    ctx.save()
    ctx.strokeStyle = hexAlpha(warnColor, 0.28)
    ctx.lineWidth = 1
    ctx.setLineDash([3, 4])
    ctx.beginPath()
    ctx.moveTo(left, y80)
    ctx.lineTo(left + pW, y80)
    ctx.stroke()
    ctx.restore()
  }

  if (props.ceiling && props.ceilingLabel) {
    ctx.save()
    ctx.font = '10px ui-sans-serif, system-ui, sans-serif'
    ctx.fillStyle = faintColor
    ctx.textAlign = 'left'
    ctx.textBaseline = 'top'
    ctx.fillText(props.ceilingLabel, left + 4, top + 3)
    ctx.restore()
  }

  const xTicks = niceTimeTicks(xMin, xMax, pW)
  ctx.save()
  ctx.font = font
  ctx.fillStyle = faintColor
  ctx.textBaseline = 'top'
  let lastLabelX = -100
  for (const t of xTicks) {
    const x = xFor(t)
    if (x < left + 16 || x > left + pW - 16) continue
    if (x - lastLabelX < 58) continue
    ctx.textAlign = 'center'
    ctx.fillText(formatTimeTick(t, spanSec), x, top + pH + 6)
    lastLabelX = x
  }
  ctx.restore()

  ctx.save()
  ctx.beginPath()
  ctx.rect(left, top - 1, pW, pH + 2)
  ctx.clip()

  const { ts, series } = aligned.value
  const visibleCount = series.filter((_, i) => !hidden.value.has(i)).length
  const baseY = yFor(Math.max(yb.min, 0))

  series.forEach((s, idx) => {
    if (hidden.value.has(idx)) return
    const color = seriesColor(idx)
    const dashed = isDashed(idx)
    const segments: { pts: Point[]; peaks: Point[] }[] = []
    let curPts: Point[] = []
    let curPeaks: Point[] = []

    for (let i = 0; i < ts.length; i++) {
      const t = ts[i]
      if (t < xMin - props.step * 4 || t > xMax + props.step * 4) continue
      const v = s.vals[i]
      if (v === null || v === undefined || Number.isNaN(v)) {
        if (curPts.length) {
          segments.push({ pts: curPts, peaks: curPeaks })
          curPts = []
          curPeaks = []
        }
        continue
      }
      const x = xFor(t)
      const y = yFor(v)
      curPts.push({ x, y })
      if (s.peaks) {
        const pv = s.peaks[i] ?? v
        curPeaks.push({ x, y: yFor(pv) })
      }
    }
    if (curPts.length) segments.push({ pts: curPts, peaks: curPeaks })

    for (const seg of segments) {
      if (seg.pts.length === 0) continue

      if (s.peaks && seg.peaks.length === seg.pts.length && seg.pts.length > 1) {
        ctx.save()
        ctx.beginPath()
        traceMonotone(ctx, seg.peaks, true)
        for (let j = seg.pts.length - 1; j >= 0; j--) {
          ctx.lineTo(seg.pts[j].x, seg.pts[j].y)
        }
        ctx.closePath()
        ctx.fillStyle = hexAlpha(color, 0.18)
        ctx.fill()

        ctx.beginPath()
        traceMonotone(ctx, seg.peaks, true)
        ctx.strokeStyle = hexAlpha(color, 0.45)
        ctx.lineWidth = 1
        ctx.setLineDash([2, 2])
        ctx.stroke()
        ctx.restore()
      }

      if (seg.pts.length > 1 && !dashed && visibleCount <= 2) {
        const grad = ctx.createLinearGradient(0, top, 0, top + pH)
        const topAlpha = visibleCount === 1 ? 0.22 : 0.16
        grad.addColorStop(0, hexAlpha(color, topAlpha))
        grad.addColorStop(1, hexAlpha(color, 0.01))

        ctx.beginPath()
        traceMonotone(ctx, seg.pts, true)
        ctx.lineTo(seg.pts[seg.pts.length - 1].x, baseY)
        ctx.lineTo(seg.pts[0].x, baseY)
        ctx.closePath()
        ctx.fillStyle = grad
        ctx.fill()
      }

      ctx.save()
      ctx.beginPath()
      if (seg.pts.length === 1) {
        ctx.arc(seg.pts[0].x, seg.pts[0].y, 2.5, 0, Math.PI * 2)
        ctx.fillStyle = color
        ctx.fill()
      } else {
        traceMonotone(ctx, seg.pts, true)
        ctx.strokeStyle = color
        ctx.lineWidth = visibleCount > 4 ? 1.35 : 2
        ctx.lineJoin = 'round'
        ctx.lineCap = 'round'
        if (dashed) ctx.setLineDash([2, 5])
        ctx.stroke()
      }
      ctx.restore()
    }
  })

  if (dragging.value) {
    const x0 = Math.max(left, Math.min(dragStartX.value, dragNowX.value))
    const x1 = Math.min(left + pW, Math.max(dragStartX.value, dragNowX.value))
    ctx.save()
    ctx.fillStyle = hexAlpha(focusColor, 0.16)
    ctx.fillRect(x0, top, x1 - x0, pH)
    ctx.strokeStyle = hexAlpha(focusColor, 0.7)
    ctx.lineWidth = 1
    ctx.beginPath()
    ctx.moveTo(Math.round(x0) + 0.5, top)
    ctx.lineTo(Math.round(x0) + 0.5, top + pH)
    ctx.moveTo(Math.round(x1) + 0.5, top)
    ctx.lineTo(Math.round(x1) + 0.5, top + pH)
    ctx.stroke()
    ctx.restore()
  }

  const hIdx = activeHoverIndex.value
  if (hIdx >= 0 && !dragging.value) {
    const hx = Math.round(xFor(ts[hIdx])) + 0.5
    ctx.save()
    ctx.strokeStyle = strongLine
    ctx.lineWidth = 1
    ctx.setLineDash([3, 3])
    ctx.beginPath()
    ctx.moveTo(hx, top)
    ctx.lineTo(hx, top + pH)
    ctx.stroke()
    ctx.setLineDash([])

    series.forEach((s, idx) => {
      if (hidden.value.has(idx)) return
      const v = s.vals[hIdx]
      if (v === null || v === undefined || Number.isNaN(v)) return
      const hy = yFor(v)
      const color = seriesColor(idx)
      ctx.beginPath()
      ctx.arc(hx, hy, 4, 0, Math.PI * 2)
      ctx.fillStyle = panelColor
      ctx.fill()
      ctx.lineWidth = 2
      ctx.strokeStyle = color
      ctx.stroke()
    })
    ctx.restore()
  }

  ctx.restore()
}

function scheduleDraw() {
  cancelAnimationFrame(rafId)
  rafId = requestAnimationFrame(draw)
}

function onPointerMove(e: PointerEvent) {
  const el = wrapEl.value
  if (!el) return
  const rect = el.getBoundingClientRect()
  const x = e.clientX - rect.left
  const y = e.clientY - rect.top
  pointerInside.value = true
  pointerX.value = x
  pointerY.value = y

  if (dragging.value) {
    dragNowX.value = x
    scheduleDraw()
    return
  }

  if (x < pad.value.left || x > width.value - pad.value.right) {
    emit('update:hoverTs', null)
    return
  }
  const t = tsFor(x)
  const idx = nearestIndex(aligned.value.ts, t)
  if (idx >= 0) emit('update:hoverTs', aligned.value.ts[idx])
  else emit('update:hoverTs', null)
}

function onPointerLeave() {
  pointerInside.value = false
  if (!dragging.value) emit('update:hoverTs', null)
}

function onPointerDown(e: PointerEvent) {
  if (e.button !== 0 || !wrapEl.value) return
  const rect = wrapEl.value.getBoundingClientRect()
  const x = e.clientX - rect.left
  if (x < pad.value.left || x > width.value - pad.value.right) return
  dragging.value = true
  dragStartX.value = x
  dragNowX.value = x
  ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
  scheduleDraw()
}

function onPointerUp(e: PointerEvent) {
  if (!dragging.value) return
  dragging.value = false
  try {
    ;(e.currentTarget as HTMLElement).releasePointerCapture(e.pointerId)
  } catch {
  }
  const dx = Math.abs(dragNowX.value - dragStartX.value)
  if (dx >= 12) {
    const t0 = tsFor(Math.min(dragStartX.value, dragNowX.value))
    const t1 = tsFor(Math.max(dragStartX.value, dragNowX.value))
    if (t1 - t0 >= Math.max(props.step, 5)) {
      zoom.value = [t0, t1]
      emit('zoomChange', true)
    }
  }
  scheduleDraw()
}

function onDblClick() {
  resetZoom()
}

function onVisible() {
  if (!document.hidden) scheduleDraw()
}

onMounted(() => {
  if (wrapEl.value) width.value = Math.max(240, wrapEl.value.clientWidth)
  resizeObs = new ResizeObserver(() => {
    if (wrapEl.value) {
      width.value = Math.max(240, wrapEl.value.clientWidth)
      scheduleDraw()
    }
  })
  if (wrapEl.value) resizeObs.observe(wrapEl.value)
  themeObs = new MutationObserver(() => {
    themeTick.value++
    scheduleDraw()
  })
  themeObs.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] })
  document.addEventListener('visibilitychange', onVisible)
  scheduleDraw()
})

onBeforeUnmount(() => {
  cancelAnimationFrame(rafId)
  resizeObs?.disconnect()
  themeObs?.disconnect()
  document.removeEventListener('visibilitychange', onVisible)
})

watch(
  () => [props.data, props.range, props.hoverTs, props.band, props.ceiling, props.height, zoom.value, hidden.value, themeTick.value],
  scheduleDraw,
  { deep: false },
)

watch(
  () => [props.spec.id, props.band],
  () => {
    if (zoom.value) {
      zoom.value = null
      emit('zoomChange', false)
    }
    hidden.value = new Set()
    scheduleDraw()
  },
)

defineExpose({ resetZoom })
</script>

<template>
  <div class="tchart">
    <div v-if="spec.series.length > 1" class="legend">
      <button
        v-for="(s, i) in spec.series"
        :key="s.key"
        type="button"
        class="leg-pill"
        :class="{ off: hidden.has(i) }"
        @click="toggleSeries(i)"
      >
        <i class="leg-line" :class="{ dashed: isDashed(i) }" :style="{ color: seriesColor(i) }"></i>
        <span>{{ s.label }}</span>
      </button>
    </div>

    <div
      ref="wrapEl"
      class="canvas-wrap"
      :style="{ height: `${height}px` }"
      @pointermove="onPointerMove"
      @pointerleave="onPointerLeave"
      @pointerdown="onPointerDown"
      @pointerup="onPointerUp"
      @dblclick="onDblClick"
    >
      <canvas ref="canvasEl" class="canvas"></canvas>

      <div v-if="dragging && dragLabel" class="drag-pill num">{{ dragLabel }}</div>

      <div v-if="tooltipData" class="tooltip" :style="tooltipStyle">
        <div class="tt-time num">{{ tooltipData.time }}</div>
        <div v-for="it in tooltipData.items" :key="it.idx" class="tt-row">
          <span class="tt-lbl">
            <i class="leg-line" :class="{ dashed: it.dashed }" :style="{ color: it.color }"></i>
            <span>{{ it.label }}</span>
          </span>
          <span class="tt-val num">
            {{ formatUnit(spec.unit, it.val) || '—' }}
            <span v-if="band && it.peak !== null && it.peak !== it.val" class="tt-peak">
              / {{ formatUnit(spec.unit, it.peak) }}
            </span>
          </span>
        </div>
      </div>
    </div>

    <div v-if="!hideFooter && footerStats" class="stats num">
      <template v-if="footerStats.dual">
        <span class="st-item">
          <i class="leg-line" :class="{ dashed: isDashed(0) }" :style="{ color: seriesColor(0) }"></i>
          <span class="muted">{{ footerStats.aLabel }}</span>
          <span>avg {{ formatUnit(spec.unit, footerStats.aAvg) || '—' }}</span>
          <span class="faint">·</span>
          <span>peak {{ formatUnit(spec.unit, footerStats.aPeak) || '—' }}</span>
        </span>
        <span class="st-item">
          <i class="leg-line" :class="{ dashed: isDashed(1) }" :style="{ color: seriesColor(1) }"></i>
          <span class="muted">{{ footerStats.bLabel }}</span>
          <span>avg {{ formatUnit(spec.unit, footerStats.bAvg) || '—' }}</span>
          <span class="faint">·</span>
          <span>peak {{ formatUnit(spec.unit, footerStats.bPeak) || '—' }}</span>
        </span>
      </template>
      <template v-else>
        <span class="st-pair"><span class="muted">Min</span> <span>{{ formatUnit(spec.unit, footerStats.min) || '—' }}</span></span>
        <span class="st-pair"><span class="muted">Avg</span> <span>{{ formatUnit(spec.unit, footerStats.avg) || '—' }}</span></span>
        <span class="st-pair"><span class="muted">Peak</span> <span>{{ formatUnit(spec.unit, footerStats.peak) || '—' }}</span></span>
      </template>
    </div>
  </div>
</template>

<style scoped>
.tchart {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.legend {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.leg-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 22px;
  padding: 0 8px;
  font-size: 11px;
  font-weight: 500;
  color: var(--muted);
  background: var(--bg);
  border: 1px solid var(--line);
  border-radius: 999px;
}

.leg-pill:hover:not(:disabled) {
  color: var(--text);
  border-color: var(--line-strong);
  background: var(--raised);
}

.leg-pill.off {
  opacity: 0.4;
  text-decoration: line-through;
}

.leg-line {
  display: inline-block;
  width: 14px;
  height: 0;
  border-top: 2px solid currentColor;
  flex: none;
}

.leg-line.dashed {
  border-top-style: dotted;
}

.canvas-wrap {
  position: relative;
  width: 100%;
  user-select: none;
  touch-action: pan-y;
  cursor: crosshair;
}

.canvas {
  display: block;
  width: 100%;
  height: 100%;
}

.drag-pill {
  position: absolute;
  top: 6px;
  left: 50%;
  transform: translateX(-50%);
  padding: 2px 8px;
  font-size: 11px;
  font-weight: 500;
  color: var(--text);
  background: var(--panel);
  border: 1px solid var(--focus);
  border-radius: 999px;
  pointer-events: none;
}

.tooltip {
  position: absolute;
  min-width: 152px;
  padding: 8px 10px;
  background: var(--panel);
  border-radius: 8px;
  box-shadow: var(--shadow-float);
  pointer-events: none;
  z-index: 15;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.tt-time {
  font-size: 11px;
  font-weight: 500;
  color: var(--muted);
  padding-bottom: 3px;
  border-bottom: 1px solid var(--line);
}

.tt-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  font-size: 12px;
}

.tt-lbl {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--muted);
}

.tt-val {
  font-weight: 600;
  color: var(--text);
}

.tt-peak {
  font-weight: 400;
  color: var(--muted);
  font-size: 11px;
}

.stats {
  display: flex;
  align-items: center;
  gap: 14px;
  flex-wrap: wrap;
  padding-top: 6px;
  border-top: 1px solid var(--line);
  font-size: 11px;
}

.st-pair {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.st-item {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
</style>
