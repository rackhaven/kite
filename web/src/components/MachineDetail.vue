<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, shallowRef, watch } from 'vue'
import ConfirmRemove from './ConfirmRemove.vue'
import CoreMatrix from './CoreMatrix.vue'
import DataTable, { type Column, type Tone } from './DataTable.vue'
import Icon from './Icon.vue'
import StorageList from './StorageList.vue'
import TelemetryChart from './TelemetryChart.vue'
import { api, HttpError } from '../lib/api'
import { formatBytes, formatPct, formatRate, formatUnit, formatUptime, formatWatts, platformLabel } from '../lib/format'
import { level, livePointFromFrame, scopeLabel, serviceSummary, sortMachines } from '../lib/overview'
import { go, machinePath, RANGES, type Range } from '../lib/router'
import { chartSpecs, isIdle, LiveBuffer, type ChartSpec } from '../lib/series'
import { isAdmin } from '../lib/session'
import { onSample, removeMachine, store } from '../lib/store'

const props = defineProps<{ name: string; range: Range }>()

const LIVE_WINDOW = 900
const RANGE_SEC: Record<Exclude<Range, 'live'>, number> = { '1h': 3600, '24h': 86400, '7d': 7 * 86400 }

const specs = shallowRef<ChartSpec[]>([])
const data = shallowRef<Record<string, number[][]>>({})
const step = ref(5)
const band = ref(false)
const win = ref<[number, number]>([0, 0])
const notFound = ref(false)
const error = ref('')
const loading = ref(true)
const coreView = ref<'bars' | 'lines'>('bars')
const confirmingRemove = ref(false)
const removing = ref(false)
const serviceQuery = ref('')
const containerQuery = ref('')
const showInactive = ref(false)
const selectedDisk = ref('')
const selectedNet = ref('')
const gpuTab = reactive<Record<string, 'util' | 'vram'>>({})
const hoverTs = ref<number | null>(null)
const zoomedCharts = reactive<Record<string, boolean>>({})
const chartRefs = new Map<string, InstanceType<typeof TelemetryChart>>()

const machine = computed(() => store.machines[props.name])
const latest = computed(() => machine.value?.latest)
const allMachines = computed(() => sortMachines(Object.values(store.machines)))

let unsubscribe: (() => void) | null = null
let generation = 0

function setChartRef(id: string, inst: unknown) {
  if (inst) chartRefs.set(id, inst as InstanceType<typeof TelemetryChart>)
  else chartRefs.delete(id)
}

function resetChartZoom(id: string) {
  chartRefs.get(id)?.resetZoom()
}

function onZoomChange(id: string, z: boolean) {
  zoomedCharts[id] = z
}

function clearInteractiveState() {
  hoverTs.value = null
  for (const k of Object.keys(zoomedCharts)) delete zoomedCharts[k]
}

async function load() {
  const gen = ++generation
  unsubscribe?.()
  unsubscribe = null
  loading.value = true
  error.value = ''
  notFound.value = false
  clearInteractiveState()
  try {
    const keys = await api.getKeys(props.name)
    const sp = chartSpecs(keys)
    const wanted = sp.flatMap((s) => s.series.map((x) => x.key))
    const now = Date.now() / 1000
    if (props.range === 'live') {
      const resp = await api.getSeries(props.name, wanted, now - LIVE_WINDOW, now, 'raw')
      if (gen !== generation) return
      const buf = new LiveBuffer(LIVE_WINDOW)
      buf.seed(resp)
      const publish = () => {
        data.value = Object.fromEntries(wanted.map((k) => [k, buf.series(k)]))
        const end = Math.max(buf.latest, Date.now() / 1000)
        win.value = [end - LIVE_WINDOW, end]
      }
      step.value = resp.step || machine.value?.interval_sec || 5
      band.value = false
      specs.value = sp
      publish()
      unsubscribe = onSample((f) => {
        if (f.machine !== props.name) return
        const p = livePointFromFrame(f)
        buf.push(p.ts, p.values)
        publish()
      })
    } else {
      const span = RANGE_SEC[props.range]
      const resp = await api.getSeries(props.name, wanted, now - span, now)
      if (gen !== generation) return
      step.value = resp.step
      band.value = resp.resolution !== 'raw'
      specs.value = sp
      data.value = resp.series
      win.value = [now - span, now]
    }
  } catch (e) {
    if (gen !== generation) return
    if (e instanceof HttpError && e.status === 404) notFound.value = true
    else if (!(e instanceof HttpError && e.status === 401)) error.value = 'Could not load data from the hub.'
  } finally {
    if (gen === generation) loading.value = false
  }
}

watch(() => [props.name, props.range], load, { immediate: true })
watch(
  () => props.name,
  () => {
    scopeFilter.value = ''
    serviceQuery.value = ''
    containerQuery.value = ''
    selectedDisk.value = ''
    selectedNet.value = ''
    showInactive.value = false
  },
)
watch(
  () => store.reconnects,
  () => {
    if (props.range === 'live') load()
  },
)

function onKey(e: KeyboardEvent) {
  if (confirmingRemove.value) return
  const tag = (e.target as HTMLElement | null)?.tagName
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return
  const idx = ['1', '2', '3', '4'].indexOf(e.key)
  if (idx !== -1 && RANGES[idx] !== props.range) {
    go(machinePath(props.name, RANGES[idx]))
  }
}

onMounted(() => window.addEventListener('keydown', onKey))
onBeforeUnmount(() => {
  generation++
  unsubscribe?.()
  window.removeEventListener('keydown', onKey)
})

function hasPoints(s: ChartSpec): boolean {
  return s.series.some((x) => (data.value[x.key]?.length ?? 0) > 0)
}

function isAllZero(s: ChartSpec): boolean {
  return s.series.every((x) => (data.value[x.key] ?? []).every((row) => row.slice(1).every((v) => Math.abs(v) < 1e-6)))
}

function maxPeak(s: ChartSpec): number {
  let m = 0
  for (const x of s.series) {
    for (const row of data.value[x.key] ?? []) {
      for (let i = 1; i < row.length; i++) m = Math.max(m, Math.abs(row[i]))
    }
  }
  return m
}

function lastVal(key: string): number | undefined {
  return data.value[key]?.at(-1)?.[1]
}

const byId = computed(() => {
  const m = new Map<string, ChartSpec>()
  for (const s of specs.value) if (hasPoints(s)) m.set(s.id, s)
  return m
})

const cpuSpec = computed(() => byId.value.get('cpu') ?? null)
const coreChart = computed(() => byId.value.get('cores') ?? null)
const liveCores = computed(() => latest.value?.cpu?.per_core_pct ?? [])

const memTotal = computed(() => latest.value?.memory?.total_bytes ?? lastVal('mem.total') ?? 0)
const memUsed = computed(() => latest.value?.memory?.used_bytes ?? lastVal('mem.used') ?? 0)
const memPct = computed(() => (memTotal.value > 0 ? (memUsed.value / memTotal.value) * 100 : 0))
const swapTotal = computed(() => latest.value?.memory?.swap_total_bytes ?? lastVal('swap.total') ?? 0)
const swapUsed = computed(() => latest.value?.memory?.swap_used_bytes ?? lastVal('swap.used') ?? 0)
const swapPct = computed(() => (swapTotal.value > 0 ? (swapUsed.value / swapTotal.value) * 100 : 0))

const memorySpec = computed<ChartSpec | null>(() => {
  const raw = byId.value.get('memory')
  if (!raw) return null
  const used = raw.series.find((s) => s.key === 'mem.used')
  const swap = raw.series.find((s) => s.key === 'swap.used')
  const series = []
  if (used) series.push({ key: used.key, label: 'RAM used' })
  if (swap && (data.value[swap.key] ?? []).some((r) => (r[1] ?? 0) > 1024 * 1024)) {
    series.push({ key: swap.key, label: 'Swap used' })
  }
  return series.length ? { id: 'memory', title: 'Memory', unit: 'bytes', series } : null
})

interface GpuPanel {
  id: string
  index: number
  name: string
  utilSpec: ChartSpec | null
  vramSpec: ChartSpec | null
  vramTotal: number
  vramUsed: number
  tempC?: number
  powerW?: number
}

const gpuPanels = computed<GpuPanel[]>(() => {
  const out: GpuPanel[] = []
  const indices = new Set<number>()
  for (const s of specs.value) {
    const m = /^gpu\.(\d+)$/.exec(s.id)
    if (m && hasPoints(s)) indices.add(Number(m[1]))
  }
  for (const idx of [...indices].sort((a, b) => a - b)) {
    const info = latest.value?.gpus?.find((g) => g.index === idx)
    const utilSpec = byId.value.get(`gpu.${idx}`) ?? null
    const rawVram = byId.value.get(`gpu.${idx}.vram`) ?? null
    const vramUsed = info?.vram_used_bytes ?? lastVal(`gpu.${idx}.vram_used`) ?? 0
    const vramTotal = info?.vram_total_bytes ?? lastVal(`gpu.${idx}.vram_total`) ?? 0
    let vramSpec: ChartSpec | null = null
    if (rawVram && (vramTotal > 0 || !isAllZero(rawVram))) {
      const usedSeries = rawVram.series.find((s) => s.key.endsWith('.vram_used'))
      if (usedSeries) {
        vramSpec = { id: rawVram.id, title: rawVram.title, unit: 'bytes', series: [{ key: usedSeries.key, label: 'VRAM used' }] }
      }
    }
    out.push({
      id: `gpu.${idx}`,
      index: idx,
      name: info?.name || `GPU ${idx}`,
      utilSpec,
      vramSpec,
      vramTotal,
      vramUsed,
      tempC: info?.temp_c,
      powerW: info?.power_w,
    })
  }
  return out
})

const batterySpec = computed(() => byId.value.get('battery') ?? null)
const powerSpec = computed(() => {
  const s = byId.value.get('power')
  return s && !isAllZero(s) ? s : null
})
const tempsSpec = computed(() => {
  const s = byId.value.get('temps')
  return s && !isAllZero(s) ? s : null
})
const servicesSpec = computed(() => byId.value.get('services') ?? null)

const diskSpecs = computed(() =>
  specs.value
    .filter((s) => s.id.startsWith('disk:') && hasPoints(s))
    .sort((a, b) => maxPeak(b) - maxPeak(a)),
)

const activeDiskSpecs = computed(() => diskSpecs.value.filter((s) => !isAllZero(s)))

watch(
  diskSpecs,
  (list) => {
    if (!list.length) return
    if (!selectedDisk.value || !list.some((s) => s.id.slice(5) === selectedDisk.value)) {
      selectedDisk.value = (activeDiskSpecs.value[0] ?? list[0]).id.slice(5)
    }
  },
  { immediate: true },
)

const currentDiskSpec = computed(() => diskSpecs.value.find((s) => s.id === `disk:${selectedDisk.value}`) ?? null)

const allNetSpecs = computed(() =>
  specs.value
    .filter((s) => s.id.startsWith('net:') && hasPoints(s))
    .sort((a, b) => maxPeak(b) - maxPeak(a)),
)
const activeNetSpecs = computed(() => allNetSpecs.value.filter((s) => !isIdle(s, data.value)))
const idleNetSpecs = computed(() => allNetSpecs.value.filter((s) => isIdle(s, data.value)))

watch(
  activeNetSpecs,
  (list) => {
    if (!list.length) {
      selectedNet.value = ''
      return
    }
    if (!selectedNet.value || !list.some((s) => s.id.slice(4) === selectedNet.value)) {
      selectedNet.value = list[0].id.slice(4)
    }
  },
  { immediate: true },
)

const currentNetSpec = computed(() => activeNetSpecs.value.find((s) => s.id === `net:${selectedNet.value}`) ?? null)

const inactiveSpecs = computed<ChartSpec[]>(() => {
  const out: ChartSpec[] = []
  const p = byId.value.get('power')
  if (p && isAllZero(p)) out.push(p)
  for (const s of specs.value) {
    if (/^gpu\.\d+\.vram$/.test(s.id) && hasPoints(s) && isAllZero(s)) {
      const idx = Number(s.id.split('.')[1])
      const g = latest.value?.gpus?.find((x) => x.index === idx)
      if (!g?.vram_total_bytes) out.push(s)
    }
  }
  return out
})

const hardwareCardsCount = computed(() => {
  let n = gpuPanels.value.length
  if (batterySpec.value) n++
  if (powerSpec.value) n++
  if (tempsSpec.value) n++
  if (servicesSpec.value) n++
  return n
})

interface KpiCell {
  label: string
  value: string
  sub?: string
  tone?: 'ok' | 'warn' | 'crit'
}

const kpis = computed<KpiCell[]>(() => {
  const s = latest.value
  if (!s) return []
  const out: KpiCell[] = []

  const cpuPct = s.cpu?.total_pct
  const cpuSub: string[] = []
  if (s.cpu?.freq_mhz) cpuSub.push(`${(s.cpu.freq_mhz / 1000).toFixed(2)} GHz`)
  if (s.cpu?.temp_c !== undefined) cpuSub.push(`${Math.round(s.cpu.temp_c)}°C`)
  if (s.cpu?.per_core_pct?.length) cpuSub.push(`${s.cpu.per_core_pct.length} cores`)
  out.push({
    label: 'CPU',
    value: cpuPct !== undefined ? formatPct(cpuPct) : '—',
    sub: cpuSub.join(' · ') || undefined,
    tone: level(cpuPct),
  })

  const mem = s.memory
  const mp = mem && mem.total_bytes > 0 ? (mem.used_bytes / mem.total_bytes) * 100 : undefined
  out.push({
    label: 'Memory',
    value: mp !== undefined ? formatPct(mp) : '—',
    sub: mem && mem.total_bytes > 0 ? `${formatBytes(mem.used_bytes)} / ${formatBytes(mem.total_bytes)}` : undefined,
    tone: level(mp),
  })

  const gpus = s.gpus ?? []
  const utils = gpus.map((g) => g.util_pct).filter((v): v is number => v !== undefined)
  if (utils.length) {
    const top = Math.max(...utils)
    const g0 = gpus[0]
    out.push({
      label: 'GPU',
      value: formatPct(top),
      sub: g0.name.replace(/\(R\)|\(TM\)/g, '').trim(),
      tone: level(top),
    })
  } else if (s.power?.platform_w !== undefined || s.power?.cpu_w !== undefined) {
    const w = s.power.platform_w ?? s.power.cpu_w
    out.push({
      label: 'Power',
      value: formatWatts(w),
      sub: s.power.platform_w !== undefined ? 'Platform draw' : 'CPU package',
    })
  } else if (s.system_temp_c !== undefined) {
    out.push({ label: 'System temp', value: `${Math.round(s.system_temp_c)}°C`, sub: 'Motherboard sensor' })
  }

  if (s.battery) {
    out.push({
      label: 'Battery',
      value: `${Math.round(s.battery.percent)}%`,
      sub:
        s.battery.watts && Math.abs(s.battery.watts) > 0.05
          ? `${s.battery.state} · ${formatWatts(Math.abs(s.battery.watts))}`
          : s.battery.state,
      tone: s.battery.percent <= 15 ? 'crit' : s.battery.percent <= 25 ? 'warn' : 'ok',
    })
  }

  let fullest: { pct: number; mount: string; used: number; total: number } | null = null
  for (const d of s.disks ?? []) {
    if (d.total_bytes <= 0) continue
    const pct = (d.used_bytes / d.total_bytes) * 100
    if (!fullest || pct > fullest.pct) {
      fullest = { pct, mount: d.mount, used: d.used_bytes, total: d.total_bytes }
    }
  }
  if (fullest) {
    out.push({
      label: `Disk ${fullest.mount}`,
      value: `${Math.round(fullest.pct)}%`,
      sub: `${formatBytes(fullest.used)} / ${formatBytes(fullest.total)}`,
      tone: level(fullest.pct),
    })
  }

  return out
})

function containerTone(v: string): Tone {
  if (v === 'running') return 'ok'
  if (v === 'restarting' || v === 'paused') return 'warn'
  if (v === 'dead') return 'crit'
  return 'muted'
}

function serviceTone(v: string): Tone {
  if (v === 'active') return 'ok'
  if (v === 'failed') return 'crit'
  if (v === 'activating' || v === 'reloading') return 'warn'
  return 'muted'
}

const containerCols: Column[] = [
  { key: 'name', label: 'Container' },
  { key: 'state', label: 'State', status: (v) => containerTone(String(v ?? '')) },
  { key: 'cpu_pct', label: 'CPU', numeric: true, format: (v) => (v === undefined ? '' : `${v.toFixed(1)}%`) },
  { key: 'mem_bytes', label: 'Memory', numeric: true, format: (v) => (v === undefined ? '' : formatBytes(v)) },
  { key: 'image', label: 'Image', mono: true },
]
const allContainers = computed(() => latest.value?.docker?.containers ?? [])
const containers = computed(() => {
  const q = containerQuery.value.trim().toLowerCase()
  if (!q) return allContainers.value
  return allContainers.value.filter((c) => c.name.toLowerCase().includes(q) || c.image.toLowerCase().includes(q))
})

const serviceCols: Column[] = [
  { key: 'name', label: 'Service', mono: true },
  { key: 'scope', label: 'Scope', format: (_v, r) => scopeLabel(r) },
  { key: 'active_state', label: 'State', status: (v) => serviceTone(String(v ?? '')) },
  { key: 'sub_state', label: 'Sub' },
  { key: 'description', label: 'Description' },
]
const svc = computed(() => serviceSummary(latest.value?.systemd?.services))
const scopeFilter = ref('')
const scopedServices = computed(() =>
  scopeFilter.value ? svc.value.rows.filter((s) => (s.scope ?? 'system') === scopeFilter.value) : svc.value.rows,
)
const services = computed(() => {
  const q = serviceQuery.value.trim().toLowerCase()
  if (!q) return scopedServices.value
  return scopedServices.value.filter(
    (s) => s.name.toLowerCase().includes(q) || (s.description ?? '').toLowerCase().includes(q),
  )
})
const servicesNote = computed(() => latest.value?.unavailable?.systemd ?? '')
const runningServices = computed(() => scopedServices.value.filter((s) => s.order === 2).length)
const failedServices = computed(() => scopedServices.value.filter((s) => s.order === 0).length)

const netCols: Column[] = [
  { key: 'name', label: 'Interface', mono: true },
  { key: 'rx_bps', label: 'In', numeric: true, format: (v) => formatRate(v) },
  { key: 'tx_bps', label: 'Out', numeric: true, format: (v) => formatRate(v) },
]
const nets = computed(() => latest.value?.net ?? [])
const disks = computed(() => latest.value?.disks ?? [])

function switchMachine(e: Event) {
  const target = (e.target as HTMLSelectElement).value
  if (target && target !== props.name) go(machinePath(target, props.range))
}

async function confirmRemove() {
  removing.value = true
  try {
    await api.deleteMachine(props.name)
    removeMachine(props.name)
    confirmingRemove.value = false
    go('#/')
  } catch {
    confirmingRemove.value = false
    error.value = 'Could not remove the machine.'
  } finally {
    removing.value = false
  }
}

function cleanGpuName(name: string): string {
  return name.replace(/\(R\)|\(TM\)/g, '').replace(/\s+/g, ' ').trim()
}
</script>

<template>
  <ConfirmRemove
    v-if="confirmingRemove"
    :name="name"
    :busy="removing"
    @cancel="confirmingRemove = false"
    @confirm="confirmRemove"
  />

  <div v-if="notFound" class="center">
    <h2>Machine “{{ name }}” not found</h2>
    <p class="muted">It may have been removed or has not reported to this hub yet.</p>
    <a href="#/" class="back-btn">
      <Icon name="arrow-left" :size="14" />
      <span>Back to machines</span>
    </a>
  </div>

  <div v-else class="detail">
    <header class="head">
      <div class="head-top">
        <div class="crumb-row">
          <a href="#/" class="back">
            <Icon name="arrow-left" :size="14" />
            <span>Machines</span>
          </a>
          <span class="slash">/</span>
          <h1>{{ name }}</h1>
          <span v-if="machine && !machine.online" class="state-pill off">Offline</span>
        </div>

        <div class="head-controls">
          <select
            v-if="allMachines.length > 1"
            class="switcher"
            aria-label="Switch machine"
            :value="name"
            @change="switchMachine"
          >
            <option v-for="m in allMachines" :key="m.name" :value="m.name">
              {{ m.name }}{{ m.online ? '' : ' (offline)' }}
            </option>
          </select>

          <nav class="seg" aria-label="Time range">
            <a
              v-for="(r, i) in RANGES"
              :key="r"
              :href="machinePath(name, r)"
              :class="{ act: r === range, busy: loading && r === range }"
              :title="`Shortcut: ${i + 1}`"
            >
              {{ r === 'live' ? 'Live' : r }}
            </a>
          </nav>
        </div>
      </div>

      <ul v-if="latest" class="meta muted num">
        <li>{{ platformLabel(latest) }}</li>
        <li v-if="latest.cpu?.model">{{ latest.cpu.model.replace(/\(R\)|\(TM\)/g, '') }}</li>
        <li v-if="latest.uptime_sec">Uptime {{ formatUptime(latest.uptime_sec) }}</li>
        <li v-if="latest.agent_version">Agent {{ latest.agent_version }}</li>
      </ul>
    </header>

    <section v-if="kpis.length" class="kpi-strip" :style="{ '--cols': kpis.length }">
      <div v-for="k in kpis" :key="k.label" class="kpi" :class="k.tone">
        <span class="kpi-lbl muted">{{ k.label }}</span>
        <strong class="kpi-val num">{{ k.value }}</strong>
        <span v-if="k.sub" class="kpi-sub muted num">{{ k.sub }}</span>
      </div>
    </section>

    <p v-if="error" class="err-box" role="alert">
      <Icon name="alert" :size="15" />
      <span>{{ error }}</span>
    </p>

    <section v-else-if="loading && !specs.length" class="hero-grid">
      <div class="panel skel-card">
        <div class="skel-bar title"></div>
        <div class="skel-bar body"></div>
      </div>
      <div class="panel skel-card">
        <div class="skel-bar title"></div>
        <div class="skel-bar body"></div>
      </div>
    </section>

    <template v-else>
      <section v-if="cpuSpec || memorySpec" class="hero-grid" :class="{ refreshing: loading }">
        <article v-if="cpuSpec" class="panel">
          <div class="panel-head">
            <div class="panel-title">
              <h2>CPU</h2>
              <span v-if="latest?.cpu?.freq_mhz" class="inline-meta num">
                {{ (latest.cpu.freq_mhz / 1000).toFixed(2) }} GHz
              </span>
              <span v-if="latest?.cpu?.temp_c !== undefined" class="inline-meta num">
                {{ Math.round(latest.cpu.temp_c) }}°C
              </span>
            </div>

            <div class="panel-right">
              <button
                v-if="zoomedCharts['cpu']"
                class="mini-btn"
                @click="resetChartZoom('cpu')"
              >
                <Icon name="reset" :size="12" />
                <span>Reset zoom</span>
              </button>
              <div v-if="liveCores.length || coreChart" class="mini-seg">
                <button :class="{ act: coreView === 'bars' }" @click="coreView = 'bars'">Cores</button>
                <button v-if="coreChart" :class="{ act: coreView === 'lines' }" @click="coreView = 'lines'">History</button>
              </div>
              <strong class="cur num" :class="level(lastVal('cpu.total'))">
                {{ formatUnit('pct', lastVal('cpu.total')) || '—' }}
              </strong>
            </div>
          </div>

          <TelemetryChart
            :ref="(inst) => setChartRef('cpu', inst)"
            v-model:hover-ts="hoverTs"
            :spec="cpuSpec"
            :data="data"
            :step="step"
            :band="band"
            :range="win"
            :height="200"
            :colors="['--cpu']"
            @zoom-change="(z) => onZoomChange('cpu', z)"
          />

          <div v-if="liveCores.length && coreView === 'bars'" class="sub-block">
            <div class="sub-head">
              <span class="muted">Per-core load</span>
              <span class="faint num">{{ liveCores.length }} logical cores</span>
            </div>
            <CoreMatrix :cores="liveCores" />
          </div>

          <div v-else-if="coreChart && coreView === 'lines'" class="sub-block">
            <div class="sub-head">
              <span class="muted">Per-core history</span>
              <button v-if="zoomedCharts['cores']" class="mini-btn" @click="resetChartZoom('cores')">
                <Icon name="reset" :size="12" />
                <span>Reset zoom</span>
              </button>
            </div>
            <TelemetryChart
              :ref="(inst) => setChartRef('cores', inst)"
              v-model:hover-ts="hoverTs"
              :spec="coreChart"
              :data="data"
              :step="step"
              :band="band"
              :range="win"
              :height="156"
              :hide-footer="true"
              @zoom-change="(z) => onZoomChange('cores', z)"
            />
          </div>
        </article>

        <article v-if="memorySpec" class="panel mem-panel">
          <div class="panel-head">
            <div class="panel-title">
              <h2>Memory</h2>
              <span class="inline-meta num">{{ Math.round(memPct) }}%</span>
            </div>
            <div class="panel-right">
              <button v-if="zoomedCharts['memory']" class="mini-btn" @click="resetChartZoom('memory')">
                <Icon name="reset" :size="12" />
                <span>Reset zoom</span>
              </button>
              <strong class="cur num" :class="level(memPct)">
                {{ formatBytes(memUsed) }} <span class="cur-of muted">/ {{ formatBytes(memTotal) }}</span>
              </strong>
            </div>
          </div>

          <div v-if="memTotal > 0" class="cap-block">
            <div class="cap-bar">
              <i class="cap-ram" :class="level(memPct)" :style="{ width: `${Math.min(100, memPct)}%` }"></i>
            </div>
            <div class="cap-meta num muted">
              <span>{{ formatBytes(memUsed) }} active</span>
              <span>{{ formatBytes(Math.max(0, memTotal - memUsed)) }} available</span>
            </div>
            <div v-if="swapTotal > 0" class="swap-row num">
              <span class="muted">Swap</span>
              <div class="swap-bar">
                <i :style="{ width: `${Math.min(100, swapPct)}%` }"></i>
              </div>
              <span class="muted">{{ formatBytes(swapUsed) }} / {{ formatBytes(swapTotal) }}</span>
            </div>
          </div>

          <TelemetryChart
            :ref="(inst) => setChartRef('memory', inst)"
            v-model:hover-ts="hoverTs"
            :spec="memorySpec"
            :data="data"
            :step="step"
            :band="band"
            :range="win"
            :height="200"
            :ceiling="memTotal || undefined"
            :ceiling-label="memTotal ? `${formatBytes(memTotal)} installed` : undefined"
            :colors="['--ram', '--c4']"
            :dashed-series="[1]"
            @zoom-change="(z) => onZoomChange('memory', z)"
          />
        </article>
      </section>

      <section
        v-if="hardwareCardsCount > 0"
        class="hw-grid"
        :class="{ single: hardwareCardsCount === 1, refreshing: loading }"
      >
        <article v-for="g in gpuPanels" :key="g.id" class="panel">
          <div class="panel-head">
            <div class="panel-title">
              <h2>{{ cleanGpuName(g.name) }}</h2>
              <span v-if="g.tempC !== undefined" class="inline-meta num">{{ Math.round(g.tempC) }}°C</span>
              <span v-if="g.powerW !== undefined" class="inline-meta num">{{ formatWatts(g.powerW) }}</span>
            </div>
            <div class="panel-right">
              <button v-if="zoomedCharts[g.id]" class="mini-btn" @click="resetChartZoom(g.id)">
                <Icon name="reset" :size="12" />
                <span>Reset zoom</span>
              </button>
              <div v-if="g.utilSpec && g.vramSpec" class="mini-seg">
                <button :class="{ act: (gpuTab[g.id] ?? 'util') === 'util' }" @click="gpuTab[g.id] = 'util'">Util</button>
                <button :class="{ act: gpuTab[g.id] === 'vram' }" @click="gpuTab[g.id] = 'vram'">VRAM</button>
              </div>
              <strong class="cur num">
                <template v-if="gpuTab[g.id] === 'vram' && g.vramSpec">
                  {{ formatBytes(g.vramUsed) }}<span v-if="g.vramTotal" class="cur-of muted"> / {{ formatBytes(g.vramTotal) }}</span>
                </template>
                <template v-else>
                  {{ formatUnit('pct', lastVal(`gpu.${g.index}.util`)) || '—' }}
                </template>
              </strong>
            </div>
          </div>

          <div v-if="g.vramTotal > 0" class="vram-row num">
            <span class="muted">VRAM</span>
            <div class="swap-bar">
              <i class="vram-fill" :style="{ width: `${Math.min(100, (g.vramUsed / g.vramTotal) * 100)}%` }"></i>
            </div>
            <span class="muted">{{ formatBytes(g.vramUsed) }} / {{ formatBytes(g.vramTotal) }}</span>
          </div>

          <TelemetryChart
            v-if="(gpuTab[g.id] ?? 'util') === 'util' && g.utilSpec"
            :ref="(inst) => setChartRef(g.id, inst)"
            v-model:hover-ts="hoverTs"
            :spec="g.utilSpec"
            :data="data"
            :step="step"
            :band="band"
            :range="win"
            :height="172"
            :colors="['--gpu']"
            @zoom-change="(z) => onZoomChange(g.id, z)"
          />
          <TelemetryChart
            v-else-if="g.vramSpec"
            :ref="(inst) => setChartRef(g.id, inst)"
            v-model:hover-ts="hoverTs"
            :spec="g.vramSpec"
            :data="data"
            :step="step"
            :band="band"
            :range="win"
            :height="172"
            :ceiling="g.vramTotal || undefined"
            :ceiling-label="g.vramTotal ? `${formatBytes(g.vramTotal)} VRAM` : undefined"
            :colors="['--ram']"
            @zoom-change="(z) => onZoomChange(g.id, z)"
          />
        </article>

        <article v-if="batterySpec" class="panel">
          <div class="panel-head">
            <div class="panel-title">
              <h2>Battery</h2>
              <span v-if="latest?.battery?.state" class="inline-meta">
                {{ latest.battery.state }}
              </span>
              <span v-if="latest?.battery?.watts && Math.abs(latest.battery.watts) > 0.05" class="inline-meta num">
                {{ formatWatts(Math.abs(latest.battery.watts)) }}
              </span>
            </div>
            <div class="panel-right">
              <button v-if="zoomedCharts['battery']" class="mini-btn" @click="resetChartZoom('battery')">
                <Icon name="reset" :size="12" />
                <span>Reset zoom</span>
              </button>
              <strong class="cur num">{{ formatUnit('pct', lastVal('battery.pct')) || '—' }}</strong>
            </div>
          </div>

          <div v-if="latest?.battery" class="cap-block compact">
            <div class="cap-bar">
              <i
                class="cap-batt"
                :class="latest.battery.percent <= 15 ? 'crit' : latest.battery.percent <= 25 ? 'warn' : 'ok'"
                :style="{ width: `${Math.max(2, Math.min(100, latest.battery.percent))}%` }"
              ></i>
            </div>
          </div>

          <TelemetryChart
            :ref="(inst) => setChartRef('battery', inst)"
            v-model:hover-ts="hoverTs"
            :spec="batterySpec"
            :data="data"
            :step="step"
            :band="band"
            :range="win"
            :height="172"
            :colors="['--ok']"
            @zoom-change="(z) => onZoomChange('battery', z)"
          />
        </article>

        <article v-if="powerSpec" class="panel">
          <div class="panel-head">
            <h2>Power</h2>
            <div class="panel-right">
              <button v-if="zoomedCharts['power']" class="mini-btn" @click="resetChartZoom('power')">
                <Icon name="reset" :size="12" />
                <span>Reset zoom</span>
              </button>
              <strong class="cur num">{{ formatUnit('watts', lastVal(powerSpec.series[0].key)) || '—' }}</strong>
            </div>
          </div>
          <TelemetryChart
            :ref="(inst) => setChartRef('power', inst)"
            v-model:hover-ts="hoverTs"
            :spec="powerSpec"
            :data="data"
            :step="step"
            :band="band"
            :range="win"
            :height="172"
            :colors="['--c4', '--cpu', '--gpu', '--ram']"
            @zoom-change="(z) => onZoomChange('power', z)"
          />
        </article>

        <article v-if="tempsSpec" class="panel">
          <div class="panel-head">
            <h2>Temperatures</h2>
            <div class="panel-right">
              <button v-if="zoomedCharts['temps']" class="mini-btn" @click="resetChartZoom('temps')">
                <Icon name="reset" :size="12" />
                <span>Reset zoom</span>
              </button>
              <strong class="cur num">{{ formatUnit('celsius', lastVal(tempsSpec.series[0].key)) || '—' }}</strong>
            </div>
          </div>
          <TelemetryChart
            :ref="(inst) => setChartRef('temps', inst)"
            v-model:hover-ts="hoverTs"
            :spec="tempsSpec"
            :data="data"
            :step="step"
            :band="band"
            :range="win"
            :height="172"
            :colors="['--c4', '--c5', '--gpu', '--cpu']"
            @zoom-change="(z) => onZoomChange('temps', z)"
          />
        </article>

        <article v-if="servicesSpec" class="panel">
          <div class="panel-head">
            <h2>Systemd units</h2>
            <div class="panel-right">
              <button v-if="zoomedCharts['services']" class="mini-btn" @click="resetChartZoom('services')">
                <Icon name="reset" :size="12" />
                <span>Reset zoom</span>
              </button>
              <strong class="cur num">{{ formatUnit('count', lastVal(servicesSpec.series[0].key)) || '—' }}</strong>
            </div>
          </div>
          <TelemetryChart
            :ref="(inst) => setChartRef('services', inst)"
            v-model:hover-ts="hoverTs"
            :spec="servicesSpec"
            :data="data"
            :step="step"
            :band="band"
            :range="win"
            :height="172"
            :colors="['--ok', '--crit', '--muted']"
            @zoom-change="(z) => onZoomChange('services', z)"
          />
        </article>
      </section>

      <section v-if="disks.length || nets.length || diskSpecs.length || activeNetSpecs.length" class="io-grid" :class="{ refreshing: loading }">
        <article v-if="disks.length || diskSpecs.length" class="panel">
          <div class="panel-head">
            <div class="panel-title">
              <h2>Storage &amp; Disk I/O</h2>
              <div v-if="diskSpecs.length > 1" class="mini-seg">
                <button
                  v-for="ds in diskSpecs"
                  :key="ds.id"
                  :class="{ act: selectedDisk === ds.id.slice(5) }"
                  @click="selectedDisk = ds.id.slice(5)"
                >
                  {{ ds.id.slice(5) }}
                </button>
              </div>
            </div>
            <div class="panel-right">
              <button v-if="zoomedCharts['disk']" class="mini-btn" @click="resetChartZoom('disk')">
                <Icon name="reset" :size="12" />
                <span>Reset zoom</span>
              </button>
              <span v-if="currentDiskSpec" class="io-live num">
                <span class="up">R {{ formatRate(lastVal(currentDiskSpec.series[0]?.key) ?? 0) }}</span>
                <span class="down">W {{ formatRate(lastVal(currentDiskSpec.series[1]?.key) ?? 0) }}</span>
              </span>
            </div>
          </div>

          <TelemetryChart
            v-if="currentDiskSpec"
            :ref="(inst) => setChartRef('disk', inst)"
            v-model:hover-ts="hoverTs"
            :spec="currentDiskSpec"
            :data="data"
            :step="step"
            :band="band"
            :range="win"
            :height="178"
            :colors="['--cpu', '--c4']"
            :dashed-series="[1]"
            :dual-stats="true"
            @zoom-change="(z) => onZoomChange('disk', z)"
          />

          <div v-if="disks.length" class="sub-block">
            <div class="sub-head">
              <span class="muted">Volumes</span>
              <span class="faint">Click a drive to inspect I/O</span>
            </div>
            <StorageList
              :disks="disks"
              :selected-mount="selectedDisk"
              :selectable="diskSpecs.length > 0"
              @select="(m) => (selectedDisk = m)"
            />
          </div>
        </article>

        <article v-if="nets.length || activeNetSpecs.length" class="panel">
          <div class="panel-head">
            <div class="panel-title">
              <h2>Network</h2>
              <div v-if="activeNetSpecs.length > 1" class="mini-seg">
                <button
                  v-for="ns in activeNetSpecs"
                  :key="ns.id"
                  :class="{ act: selectedNet === ns.id.slice(4) }"
                  @click="selectedNet = ns.id.slice(4)"
                >
                  {{ ns.id.slice(4) }}
                </button>
              </div>
              <span v-else-if="currentNetSpec" class="inline-meta mono">{{ currentNetSpec.id.slice(4) }}</span>
            </div>
            <div class="panel-right">
              <button v-if="zoomedCharts['net']" class="mini-btn" @click="resetChartZoom('net')">
                <Icon name="reset" :size="12" />
                <span>Reset zoom</span>
              </button>
              <span v-if="currentNetSpec" class="io-live num">
                <span class="net-in">In {{ formatRate(lastVal(currentNetSpec.series[0]?.key) ?? 0) }}</span>
                <span class="net-out">Out {{ formatRate(lastVal(currentNetSpec.series[1]?.key) ?? 0) }}</span>
              </span>
            </div>
          </div>

          <TelemetryChart
            v-if="currentNetSpec"
            :ref="(inst) => setChartRef('net', inst)"
            v-model:hover-ts="hoverTs"
            :spec="currentNetSpec"
            :data="data"
            :step="step"
            :band="band"
            :range="win"
            :height="178"
            :colors="['--ram', '--gpu']"
            :dashed-series="[1]"
            :dual-stats="true"
            @zoom-change="(z) => onZoomChange('net', z)"
          />
          <p v-else class="muted quiet-note">All network interfaces are currently idle (&lt; 1 KB/s).</p>

          <div v-if="nets.length" class="sub-block">
            <div class="sub-head">
              <span class="muted">Interfaces</span>
              <span v-if="idleNetSpecs.length" class="faint">{{ idleNetSpecs.length }} idle</span>
            </div>
            <DataTable :columns="netCols" :rows="nets" :dim="(r) => (r.rx_bps ?? 0) + (r.tx_bps ?? 0) < 1024" initial-sort="rx_bps" />
          </div>
        </article>
      </section>

      <div v-if="inactiveSpecs.length" class="inactive-bar">
        <button class="inactive-toggle" @click="showInactive = !showInactive">
          <Icon name="chevron-right" :size="14" class="inact-chev" :class="{ open: showInactive }" />
          <span>{{ inactiveSpecs.length }} flat {{ inactiveSpecs.length === 1 ? 'sensor' : 'sensors' }} at 0 in this range</span>
          <span class="faint">({{ inactiveSpecs.map((s) => s.title).join(', ') }})</span>
        </button>

        <div v-if="showInactive" class="hw-grid inactive-grid">
          <article v-for="s in inactiveSpecs" :key="s.id" class="panel">
            <div class="panel-head">
              <h2>{{ s.title }}</h2>
              <strong class="cur num muted">{{ formatUnit(s.unit, lastVal(s.series[0].key)) || '0' }}</strong>
            </div>
            <TelemetryChart
              v-model:hover-ts="hoverTs"
              :spec="s"
              :data="data"
              :step="step"
              :band="band"
              :range="win"
              :height="140"
              :colors="['--muted']"
            />
          </article>
        </div>
      </div>

      <div v-if="!cpuSpec && !memorySpec && !hardwareCardsCount && !disks.length && !nets.length && !loading" class="panel empty-range">
        <p class="muted">No metric samples recorded in this time range.</p>
      </div>
    </template>

    <section v-if="latest?.docker" class="panel">
      <div class="panel-head table-head">
        <div class="panel-title">
          <h2>Containers</h2>
          <span class="muted meta-count num">
            {{ allContainers.filter((c) => c.state === 'running').length }} / {{ allContainers.length }} running
          </span>
        </div>
        <div v-if="allContainers.length > 4" class="inline-search">
          <Icon name="search" :size="13" class="inline-ic" />
          <input v-model="containerQuery" type="search" placeholder="Filter containers" aria-label="Filter containers" />
        </div>
      </div>
      <DataTable
        :columns="containerCols"
        :rows="containers"
        :dim="(r) => r.state !== 'running'"
        initial-sort="name"
        empty-text="No matching containers."
      />
    </section>

    <section v-if="svc.total || servicesNote" class="panel">
      <div class="panel-head table-head">
        <div class="panel-title">
          <h2>Services</h2>
          <template v-if="svc.total">
            <span class="muted meta-count num">{{ runningServices }} / {{ scopedServices.length }} running</span>
            <span v-if="failedServices" class="badge crit num">{{ failedServices }} failed</span>
          </template>
        </div>

        <div class="table-controls">
          <div v-if="svc.total > 5" class="inline-search">
            <Icon name="search" :size="13" class="inline-ic" />
            <input v-model="serviceQuery" type="search" placeholder="Filter services" aria-label="Filter services" />
          </div>
          <div v-if="svc.scopes.length > 1" class="scope-seg" role="group" aria-label="Service scope">
            <button v-for="f in ['', ...svc.scopes]" :key="f" :class="{ act: scopeFilter === f }" @click="scopeFilter = f">
              {{ f === '' ? 'All' : f }}
            </button>
          </div>
        </div>
      </div>

      <p v-if="servicesNote" class="muted note">
        {{ svc.total ? 'Not everything could be read: ' : 'Could not read services: ' }}{{ servicesNote }}
      </p>
      <DataTable
        v-if="svc.total"
        :columns="serviceCols"
        :rows="services"
        :dim="(r) => r.active_state !== 'active'"
        initial-sort="order"
        :max-rows="10"
        :reset-key="`${name}:${scopeFilter}:${serviceQuery}`"
        empty-text="No matching services."
      />
    </section>

    <section v-if="isAdmin(store.session)" class="danger-zone">
      <div>
        <h3>Remove machine</h3>
        <p class="muted">Delete {{ name }} and all recorded history from this hub.</p>
      </div>
      <button class="btn-danger" @click="confirmingRemove = true">
        <Icon name="trash" :size="14" />
        <span>Remove machine</span>
      </button>
    </section>
  </div>
</template>

<style scoped>
.detail {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.head {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.head-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.crumb-row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex-wrap: wrap;
}

.back {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  text-decoration: none;
  font-size: 13px;
  color: var(--muted);
  transition: color var(--t-fast);
}

.back:hover {
  color: var(--text);
}

.slash {
  color: var(--line-strong);
  font-size: 14px;
}

h1 {
  font-size: 22px;
  font-weight: 600;
  letter-spacing: -0.02em;
  margin: 0;
}

.state-pill.off {
  font-size: 11px;
  font-weight: 500;
  color: var(--muted);
  background: var(--raised);
  border: 1px solid var(--line);
  border-radius: 999px;
  padding: 1px 8px;
}

.head-controls {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.switcher {
  height: 32px;
  padding: 0 10px;
  font-size: 13px;
  background: var(--panel);
  border-color: var(--line-strong);
}

.seg {
  display: inline-flex;
  padding: 2px;
  gap: 2px;
  background: var(--panel);
  border: 1px solid var(--line-strong);
  border-radius: var(--r-sm);
}

.seg a {
  display: inline-flex;
  align-items: center;
  height: 26px;
  padding: 0 11px;
  text-decoration: none;
  color: var(--muted);
  font-size: 12px;
  font-weight: 500;
  border-radius: 4px;
  transition: color var(--t-fast), background-color var(--t-fast);
}

.seg a:hover {
  color: var(--text);
}

.seg a.act {
  background: var(--raised);
  color: var(--text);
}

.seg a.busy {
  opacity: 0.7;
}

.meta {
  list-style: none;
  padding: 0;
  margin: 0;
  font-size: 13px;
  display: flex;
  align-items: center;
  row-gap: 4px;
  column-gap: 16px;
  flex-wrap: wrap;
}

.meta li {
  position: relative;
  white-space: nowrap;
}

.meta li + li::before {
  content: '·';
  position: absolute;
  left: -10px;
  color: var(--line-strong);
}

.kpi-strip {
  display: grid;
  grid-template-columns: repeat(var(--cols, 4), minmax(0, 1fr));
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: var(--r-md);
  overflow: hidden;
}

.kpi {
  display: flex;
  flex-direction: column;
  gap: 3px;
  padding: 14px 16px;
  border-right: 1px solid var(--line);
  min-width: 0;
}

.kpi:last-child {
  border-right: 0;
}

.kpi-lbl {
  font-size: 12px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.kpi-val {
  font-size: 23px;
  font-weight: 600;
  letter-spacing: -0.02em;
  line-height: 1.2;
}

.kpi-sub {
  font-size: 12px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.kpi.warn .kpi-val {
  color: var(--warn);
}

.kpi.crit .kpi-val {
  color: var(--crit);
}

.hero-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.32fr) minmax(0, 1fr);
  gap: 14px;
  align-items: stretch;
  transition: opacity var(--t-fast);
}

.hw-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
  align-items: start;
  transition: opacity var(--t-fast);
}

.hw-grid.single {
  grid-template-columns: minmax(0, 1fr);
}

.io-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
  align-items: start;
  transition: opacity var(--t-fast);
}

.refreshing {
  opacity: 0.62;
}

.panel {
  display: flex;
  flex-direction: column;
  gap: 12px;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: var(--r-md);
  padding: 16px;
  min-width: 0;
}

.panel-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.panel-head.table-head {
  margin-bottom: -4px;
}

.panel-title {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex-wrap: wrap;
}

.panel-right {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-left: auto;
}

h2 {
  font-size: 14px;
  font-weight: 600;
  margin: 0;
}

.inline-meta {
  font-size: 12px;
  font-weight: 400;
  color: var(--muted);
}

.cur {
  font-size: 15px;
  font-weight: 600;
}

.cur.warn {
  color: var(--warn);
}

.cur.crit {
  color: var(--crit);
}

.cur-of {
  font-size: 12px;
  font-weight: 400;
}

.io-live {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  font-size: 12px;
  font-weight: 600;
}

.io-live .up {
  color: var(--cpu);
}

.io-live .down {
  color: var(--c4);
}

.io-live .net-in {
  color: var(--ram);
}

.io-live .net-out {
  color: var(--gpu);
}

.mini-btn {
  height: 24px;
  padding: 0 8px;
  font-size: 11px;
  color: var(--muted);
}

.mini-seg {
  display: inline-flex;
  padding: 2px;
  gap: 2px;
  background: var(--bg);
  border: 1px solid var(--line);
  border-radius: var(--r-sm);
}

.mini-seg button {
  height: 22px;
  padding: 0 8px;
  border: 0;
  background: transparent;
  color: var(--muted);
  font-size: 11px;
  border-radius: 4px;
}

.mini-seg button.act {
  background: var(--raised);
  color: var(--text);
}

.sub-block {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding-top: 10px;
  border-top: 1px solid var(--line);
}

.sub-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 12px;
}

.cap-block {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.cap-block.compact {
  margin-top: -4px;
}

.cap-bar {
  height: 8px;
  background: var(--bg);
  border: 1px solid var(--line);
  border-radius: 999px;
  overflow: hidden;
}

.cap-ram,
.cap-batt {
  display: block;
  height: 100%;
  border-radius: 999px;
  transition: width 300ms ease;
}

.cap-ram {
  background: var(--ram);
}

.cap-ram.warn,
.cap-batt.warn {
  background: var(--warn);
}

.cap-ram.crit,
.cap-batt.crit {
  background: var(--crit);
}

.cap-batt.ok {
  background: var(--ok);
}

.cap-meta {
  display: flex;
  justify-content: space-between;
  font-size: 11px;
}

.swap-row,
.vram-row {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 11px;
}

.swap-bar {
  flex: 1;
  height: 4px;
  background: var(--line);
  border-radius: 999px;
  overflow: hidden;
}

.swap-bar i {
  display: block;
  height: 100%;
  background: var(--c4);
  border-radius: 999px;
  transition: width 300ms ease;
}

.swap-bar .vram-fill {
  background: var(--ram);
}

.quiet-note {
  margin: 0;
  padding: 20px 0;
  text-align: center;
  font-size: 13px;
}

.inactive-bar {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.inactive-toggle {
  align-self: flex-start;
  height: 30px;
  padding: 0 10px;
  font-size: 12px;
  font-weight: 400;
  color: var(--muted);
  background: var(--panel);
  border-color: var(--line);
}

.inact-chev {
  transition: transform var(--t-fast);
}

.inact-chev.open {
  transform: rotate(90deg);
}

.inactive-grid {
  margin-top: 2px;
}

.meta-count {
  font-size: 12px;
}

.table-controls {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.inline-search {
  position: relative;
  display: flex;
  align-items: center;
}

.inline-ic {
  position: absolute;
  left: 9px;
  color: var(--faint);
  pointer-events: none;
}

.inline-search input {
  height: 28px;
  width: 190px;
  padding: 0 10px 0 28px;
  font-size: 12px;
}

.scope-seg {
  display: inline-flex;
  padding: 2px;
  gap: 2px;
  background: var(--bg);
  border: 1px solid var(--line-strong);
  border-radius: var(--r-sm);
}

.scope-seg button {
  height: 22px;
  padding: 0 8px;
  border: 0;
  background: transparent;
  color: var(--muted);
  font-size: 11px;
  border-radius: 4px;
}

.scope-seg button.act {
  background: var(--raised);
  color: var(--text);
}

.badge {
  font-size: 11px;
  font-weight: 500;
  border-radius: 999px;
  padding: 1px 8px;
}

.badge.crit {
  color: var(--crit);
  background: var(--crit-soft);
}

.note {
  font-size: 12px;
  margin: 0;
  overflow-wrap: anywhere;
}

.err-box {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  padding: 10px 14px;
  font-size: 13px;
  color: var(--crit);
  background: var(--crit-soft);
  border-radius: var(--r-md);
}

.empty-range {
  text-align: center;
  padding: 36px 16px;
}

.empty-range p {
  margin: 0;
  font-size: 13px;
}

.skel-card {
  gap: 12px;
}

.skel-bar {
  background: var(--raised);
  border-radius: var(--r-sm);
}

.skel-bar.title {
  width: 140px;
  height: 16px;
}

.skel-bar.body {
  width: 100%;
  height: 200px;
}

.danger-zone {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
  padding: 14px 16px;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: var(--r-md);
}

.danger-zone h3 {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
}

.danger-zone p {
  margin: 2px 0 0;
  font-size: 12px;
}

.center {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  text-align: center;
  padding: 64px 16px;
}

.center h2 {
  font-size: 18px;
}

.center p {
  margin: 0 0 8px;
  font-size: 13px;
}

.back-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 32px;
  padding: 0 12px;
  border-radius: var(--r-sm);
  border: 1px solid var(--line-strong);
  background: var(--panel);
  text-decoration: none;
  font-size: 13px;
  font-weight: 500;
}

.back-btn:hover {
  background: var(--raised);
}

@media (max-width: 1020px) {
  .hero-grid,
  .hw-grid,
  .io-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 720px) {
  .kpi-strip {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .kpi {
    border-bottom: 1px solid var(--line);
  }
  .kpi:nth-child(2n) {
    border-right: 0;
  }
  .kpi:nth-last-child(-n + 2) {
    border-bottom: 0;
  }
  .inline-search input {
    width: 150px;
  }
}
</style>
