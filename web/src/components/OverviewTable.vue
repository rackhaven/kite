<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import AddMachine from './AddMachine.vue'
import Icon from './Icon.vue'
import { nowSec } from '../lib/clock'
import { formatBytes, formatPct, formatRate, formatUptime } from '../lib/format'
import { level, overviewRow, serviceSummary, sortMachines, type OverviewRow } from '../lib/overview'
import { go, machinePath } from '../lib/router'
import { store } from '../lib/store'
import type { MachineInfo } from '../lib/types'

type SortKey = 'name' | 'cpu' | 'ram' | 'gpu' | 'power' | 'disk'
type StatusFilter = 'all' | 'online' | 'offline'
type ViewMode = 'auto' | 'cards' | 'table'

interface RichRow extends OverviewRow {
  powerNum?: number
  ramHint?: string
  cpuHint?: string
  gpuName?: string
  diskFree?: string
  uptime?: string
  batteryLabel?: string
  netSummary?: string
  failedServices: number
  hasAlert: boolean
}

function initialView(): ViewMode {
  try {
    const saved = localStorage.getItem('kite.overview.view')
    if (saved === 'cards' || saved === 'table') return saved
  } catch {
  }
  return 'auto'
}

const adding = ref(false)
const query = ref('')
const statusFilter = ref<StatusFilter>('all')
const viewPref = ref<ViewMode>(initialView())
const sortKey = ref<SortKey>('name')
const sortAsc = ref(true)
const searchEl = ref<HTMLInputElement>()

function setView(mode: 'cards' | 'table') {
  viewPref.value = mode
  try {
    localStorage.setItem('kite.overview.view', mode)
  } catch {
  }
}

function powerNumeric(m: MachineInfo): number | undefined {
  const s = m.latest
  const bw = s.battery?.watts
  if (bw !== undefined) return Math.abs(bw)
  const gpus = (s.gpus ?? []).map((g) => g.power_w).filter((v): v is number => v !== undefined)
  if (gpus.length) return gpus.reduce((a, b) => a + b, 0)
  return s.power?.cpu_w
}

function enrich(m: MachineInfo): RichRow {
  const base = overviewRow(m, nowSec.value)
  const s = m.latest
  const mem = s.memory
  const failedServices = serviceSummary(s.systemd?.services).failed
  const hasAlert =
    m.online &&
    (level(base.cpu) !== 'ok' ||
      level(base.ram) !== 'ok' ||
      level(base.disk?.pct) !== 'ok' ||
      failedServices > 0)

  const cpuParts: string[] = []
  if (s.cpu?.freq_mhz) cpuParts.push(`${(s.cpu.freq_mhz / 1000).toFixed(2)} GHz`)
  if (s.cpu?.temp_c !== undefined) cpuParts.push(`${Math.round(s.cpu.temp_c)}°C`)
  if (s.cpu?.per_core_pct?.length) cpuParts.push(`${s.cpu.per_core_pct.length}c`)

  const g0 = s.gpus?.[0]
  const gpuName = g0?.name ? g0.name.replace(/\(R\)|\(TM\)/g, '').replace(/\s+/g, ' ').trim() : undefined

  let diskFree: string | undefined
  if (base.disk) {
    const match = (s.disks ?? []).find((d) => d.mount === base.disk!.mount)
    if (match) diskFree = `${formatBytes(Math.max(0, match.total_bytes - match.used_bytes))} free`
  }

  let rx = 0
  let tx = 0
  for (const n of s.net ?? []) {
    rx += n.rx_bps ?? 0
    tx += n.tx_bps ?? 0
  }
  const netSummary = rx + tx >= 1024 ? `↓ ${formatRate(rx)} · ↑ ${formatRate(tx)}` : undefined

  const batteryLabel = s.battery ? `${Math.round(s.battery.percent)}% ${s.battery.state}` : undefined

  return {
    ...base,
    powerNum: powerNumeric(m),
    ramHint: mem && mem.total_bytes > 0 ? `${formatBytes(mem.used_bytes)} / ${formatBytes(mem.total_bytes)}` : undefined,
    cpuHint: cpuParts.join(' · ') || undefined,
    gpuName,
    diskFree,
    uptime: s.uptime_sec ? `Up ${formatUptime(s.uptime_sec)}` : undefined,
    batteryLabel,
    netSummary,
    failedServices,
    hasAlert,
  }
}

const allRows = computed<RichRow[]>(() => sortMachines(Object.values(store.machines)).map(enrich))

const summary = computed(() => {
  const total = allRows.value.length
  const online = allRows.value.filter((r) => r.online).length
  const offline = total - online
  const alerts = allRows.value.filter((r) => r.hasAlert).length
  return { total, online, offline, alerts }
})

const activeView = computed<'cards' | 'table'>(() => {
  if (viewPref.value !== 'auto') return viewPref.value
  return summary.value.total <= 6 ? 'cards' : 'table'
})

const filtered = computed(() => {
  const q = query.value.trim().toLowerCase()
  return allRows.value.filter((r) => {
    if (statusFilter.value === 'online' && !r.online) return false
    if (statusFilter.value === 'offline' && r.online) return false
    if (q && !r.name.toLowerCase().includes(q) && !r.platform.toLowerCase().includes(q)) return false
    return true
  })
})

function metricVal(r: RichRow, k: Exclude<SortKey, 'name'>): number | undefined {
  if (!r.online) return undefined
  switch (k) {
    case 'cpu':
      return r.cpu
    case 'ram':
      return r.ram
    case 'gpu':
      return r.gpu
    case 'power':
      return r.powerNum
    case 'disk':
      return r.disk?.pct
  }
}

const rows = computed(() => {
  const list = [...filtered.value]
  const k = sortKey.value
  const dir = sortAsc.value ? 1 : -1
  return list.sort((a, b) => {
    if (a.online !== b.online) return a.online ? -1 : 1
    if (k === 'name') {
      return (a.name.localeCompare(b.name, undefined, { sensitivity: 'base' }) || a.name.localeCompare(b.name)) * dir
    }
    const x = metricVal(a, k)
    const y = metricVal(b, k)
    if (x === y) return a.name.localeCompare(b.name, undefined, { sensitivity: 'base' })
    if (x === undefined) return 1
    if (y === undefined) return -1
    return (x - y) * dir
  })
})

function sortBy(key: SortKey) {
  if (sortKey.value === key) {
    sortAsc.value = !sortAsc.value
  } else {
    sortKey.value = key
    sortAsc.value = key === 'name'
  }
}

function ariaSort(key: SortKey): 'ascending' | 'descending' | 'none' {
  if (sortKey.value !== key) return 'none'
  return sortAsc.value ? 'ascending' : 'descending'
}

function onRowClick(e: MouseEvent, name: string) {
  if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return
  if ((e.target as HTMLElement | null)?.closest('a')) return
  go(machinePath(name))
}

function clearFilters() {
  query.value = ''
  statusFilter.value = 'all'
}

function onKey(e: KeyboardEvent) {
  if (adding.value) return
  const tag = (e.target as HTMLElement | null)?.tagName
  const typing = tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT'
  if (e.key === '/' && !typing && allRows.value.length > 0) {
    e.preventDefault()
    searchEl.value?.focus()
  } else if (e.key === 'Escape' && document.activeElement === searchEl.value) {
    query.value = ''
    searchEl.value?.blur()
  }
}

onMounted(() => window.addEventListener('keydown', onKey))
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))

const barWidth = (v?: number) => `${Math.max(0, Math.min(100, v ?? 0))}%`
</script>

<template>
  <AddMachine v-if="adding" @close="adding = false" />

  <section class="head">
    <div class="title-col">
      <h1>Machines</h1>
      <p v-if="summary.total > 0" class="sub muted num">
        <span>{{ summary.online }} online</span>
        <template v-if="summary.offline > 0">
          <span class="sep">·</span>
          <span>{{ summary.offline }} offline</span>
        </template>
        <template v-if="summary.alerts > 0">
          <span class="sep">·</span>
          <span class="alert-text">{{ summary.alerts }} needing attention</span>
        </template>
      </p>
      <p v-else class="sub muted">Monitor CPU, memory, GPU, power, disks and services across your machines</p>
    </div>

    <div class="controls">
      <div v-if="summary.total > 1" class="search-box">
        <Icon name="search" :size="14" class="search-ic" />
        <input
          ref="searchEl"
          v-model="query"
          type="search"
          placeholder="Filter machines"
          aria-label="Filter machines"
        />
        <kbd v-if="!query" class="search-kbd">/</kbd>
      </div>

      <div v-if="summary.offline > 0" class="seg" role="group" aria-label="Status filter">
        <button
          v-for="f in (['all', 'online', 'offline'] as StatusFilter[])"
          :key="f"
          :class="{ act: statusFilter === f }"
          @click="statusFilter = f"
        >
          {{ f === 'all' ? 'All' : f === 'online' ? 'Online' : 'Offline' }}
        </button>
      </div>

      <div v-if="summary.total > 0" class="seg desktop-seg" role="group" aria-label="View layout">
        <button :class="{ act: activeView === 'cards' }" @click="setView('cards')">Cards</button>
        <button :class="{ act: activeView === 'table' }" @click="setView('table')">Table</button>
      </div>

      <button class="btn-primary" @click="adding = true">
        <Icon name="plus" :size="14" />
        <span>Add machine</span>
      </button>
    </div>
  </section>

  <div v-if="summary.total === 0" class="empty">
    <div class="empty-ic"><Icon name="server" :size="20" /></div>
    <h2>No machines reporting yet</h2>
    <p class="muted">Install the lightweight Kite agent on a Linux, Windows, or Docker host to start streaming live telemetry.</p>
    <button class="btn-primary" @click="adding = true">
      <Icon name="plus" :size="14" />
      <span>Add your first machine</span>
    </button>
  </div>

  <div v-else-if="rows.length === 0" class="empty compact">
    <p class="muted">No machines match your current filter.</p>
    <button @click="clearFilters">Clear filter</button>
  </div>

  <template v-else>
    <div v-if="activeView === 'cards'" class="card-grid" :class="{ lone: rows.length === 1 }">
      <a
        v-for="r in rows"
        :key="r.name"
        :href="machinePath(r.name)"
        class="fcard"
        :class="{ off: !r.online }"
      >
        <div class="fcard-head">
          <div class="fcard-id">
            <span class="mname">{{ r.name }}</span>
            <span class="tag">{{ r.platform }}</span>
            <span v-if="!r.online" class="tag">Offline</span>
            <span v-if="r.failedServices > 0" class="pill crit num">{{ r.failedServices }} failed</span>
          </div>
          <div class="fcard-right">
            <span v-if="r.online && r.uptime" class="muted num up">{{ r.uptime }}</span>
            <Icon name="chevron-right" :size="15" class="row-chev" />
          </div>
        </div>

        <div v-if="r.online" class="fcard-metrics num">
          <div class="fm" :class="level(r.cpu)">
            <div class="fm-top">
              <span class="muted">CPU</span>
              <strong>{{ r.cpu !== undefined ? formatPct(r.cpu) : '—' }}</strong>
            </div>
            <span class="fbar"><i class="cpu" :style="{ width: barWidth(r.cpu) }"></i></span>
            <span class="fm-sub faint">{{ r.cpuHint ?? '—' }}</span>
          </div>

          <div class="fm" :class="level(r.ram)">
            <div class="fm-top">
              <span class="muted">Memory</span>
              <strong>{{ r.ram !== undefined ? formatPct(r.ram) : '—' }}</strong>
            </div>
            <span class="fbar"><i class="ram" :style="{ width: barWidth(r.ram) }"></i></span>
            <span class="fm-sub faint">{{ r.ramHint ?? '—' }}</span>
          </div>

          <div class="fm" :class="level(r.gpu)">
            <div class="fm-top">
              <span class="muted">GPU</span>
              <strong>{{ r.gpu !== undefined ? formatPct(r.gpu) : '—' }}</strong>
            </div>
            <span class="fbar"><i class="gpu" :style="{ width: barWidth(r.gpu) }"></i></span>
            <span class="fm-sub faint">{{ r.gpuName ?? r.gpuNote ?? 'No GPU' }}</span>
          </div>

          <div class="fm" :class="level(r.disk?.pct)">
            <div class="fm-top">
              <span class="muted">Disk <span v-if="r.disk" class="mono">{{ r.disk.mount }}</span></span>
              <strong>{{ r.disk ? `${r.disk.pct}%` : '—' }}</strong>
            </div>
            <span class="fbar"><i class="disk" :style="{ width: barWidth(r.disk?.pct) }"></i></span>
            <span class="fm-sub faint">{{ r.diskFree ?? '—' }}</span>
          </div>
        </div>

        <p v-else class="muted mcard-off num">Offline · last seen {{ r.lastSeenAgo }}</p>

        <div v-if="r.online && (r.batteryLabel || r.power || r.netSummary)" class="fcard-foot num muted">
          <span v-if="r.batteryLabel">{{ r.batteryLabel }}</span>
          <span v-else-if="r.power">{{ r.power }}</span>
          <span v-if="r.netSummary" class="foot-net">{{ r.netSummary }}</span>
        </div>
      </a>
    </div>

    <div v-else class="wrap desktop-only">
      <table>
        <thead>
          <tr>
            <th :aria-sort="ariaSort('name')" @click="sortBy('name')">
              <span class="th-in">
                <span>Machine</span>
                <Icon v-if="sortKey === 'name'" :name="sortAsc ? 'sort-asc' : 'sort-desc'" :size="13" />
              </span>
            </th>
            <th class="num" :aria-sort="ariaSort('cpu')" @click="sortBy('cpu')">
              <span class="th-in end">
                <span>CPU</span>
                <Icon v-if="sortKey === 'cpu'" :name="sortAsc ? 'sort-asc' : 'sort-desc'" :size="13" />
              </span>
            </th>
            <th class="num" :aria-sort="ariaSort('ram')" @click="sortBy('ram')">
              <span class="th-in end">
                <span>RAM</span>
                <Icon v-if="sortKey === 'ram'" :name="sortAsc ? 'sort-asc' : 'sort-desc'" :size="13" />
              </span>
            </th>
            <th class="num" :aria-sort="ariaSort('gpu')" @click="sortBy('gpu')">
              <span class="th-in end">
                <span>GPU</span>
                <Icon v-if="sortKey === 'gpu'" :name="sortAsc ? 'sort-asc' : 'sort-desc'" :size="13" />
              </span>
            </th>
            <th class="num" :aria-sort="ariaSort('power')" @click="sortBy('power')">
              <span class="th-in end">
                <span>Power</span>
                <Icon v-if="sortKey === 'power'" :name="sortAsc ? 'sort-asc' : 'sort-desc'" :size="13" />
              </span>
            </th>
            <th class="num" :aria-sort="ariaSort('disk')" @click="sortBy('disk')">
              <span class="th-in end">
                <span>Fullest disk</span>
                <Icon v-if="sortKey === 'disk'" :name="sortAsc ? 'sort-asc' : 'sort-desc'" :size="13" />
              </span>
            </th>
            <th class="chev-col" aria-hidden="true"></th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="r in rows" :key="r.name" :class="{ off: !r.online }" @click="onRowClick($event, r.name)">
            <td class="name-cell">
              <a :href="machinePath(r.name)" class="machine-link">
                <span class="mname">{{ r.name }}</span>
              </a>
              <span class="tag">{{ r.platform }}</span>
              <span v-if="!r.online" class="tag">Offline</span>
              <span v-if="r.failedServices > 0" class="pill crit num">{{ r.failedServices }} failed</span>
            </td>
            <template v-if="r.online">
              <td class="num" :class="level(r.cpu)">
                <div class="meter">
                  <span class="bar"><i class="cpu" :style="{ width: barWidth(r.cpu) }"></i></span>
                  <span class="val">{{ r.cpu !== undefined ? formatPct(r.cpu) : '—' }}</span>
                </div>
              </td>
              <td class="num" :class="level(r.ram)" :title="r.ramHint">
                <div class="meter">
                  <span class="bar"><i class="ram" :style="{ width: barWidth(r.ram) }"></i></span>
                  <span class="val">{{ r.ram !== undefined ? formatPct(r.ram) : '—' }}</span>
                </div>
              </td>
              <td class="num" :class="level(r.gpu)">
                <div v-if="r.gpu !== undefined" class="meter">
                  <span class="bar"><i class="gpu" :style="{ width: barWidth(r.gpu) }"></i></span>
                  <span class="val">{{ formatPct(r.gpu) }}</span>
                </div>
                <span v-else class="faint">{{ r.gpuNote ?? '—' }}</span>
              </td>
              <td class="num">
                <span v-if="r.power">{{ r.power }}</span>
                <span v-else class="faint">—</span>
              </td>
              <td class="num" :class="level(r.disk?.pct)">
                <div v-if="r.disk" class="meter">
                  <span class="bar"><i class="disk" :style="{ width: barWidth(r.disk.pct) }"></i></span>
                  <span class="val">{{ r.disk.pct }}%</span>
                  <span class="mount mono muted">{{ r.disk.mount }}</span>
                </div>
                <span v-else class="faint">—</span>
              </td>
            </template>
            <td v-else colspan="5" class="muted offline-note num">
              Offline · last seen {{ r.lastSeenAgo }}
            </td>
            <td class="chev-cell">
              <Icon name="chevron-right" :size="14" class="row-chev" />
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </template>
</template>

<style scoped>
.head {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
  margin-bottom: 16px;
}

.title-col {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

h1 {
  margin: 0;
  font-size: 22px;
  font-weight: 600;
  letter-spacing: -0.02em;
}

.sub {
  margin: 0;
  font-size: 13px;
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.sep {
  color: var(--line-strong);
}

.alert-text {
  color: var(--warn);
  font-weight: 500;
}

.controls {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.search-box {
  position: relative;
  display: flex;
  align-items: center;
}

.search-ic {
  position: absolute;
  left: 10px;
  color: var(--faint);
  pointer-events: none;
}

.search-box input {
  height: 32px;
  width: 210px;
  padding: 0 30px 0 30px;
  font-size: 13px;
  background: var(--panel);
}

.search-kbd {
  position: absolute;
  right: 6px;
  pointer-events: none;
}

.seg {
  display: inline-flex;
  padding: 2px;
  gap: 2px;
  background: var(--panel);
  border: 1px solid var(--line-strong);
  border-radius: var(--r-sm);
}

.seg button {
  height: 26px;
  padding: 0 10px;
  border: 0;
  background: transparent;
  color: var(--muted);
  font-size: 12px;
  border-radius: 4px;
}

.seg button.act {
  background: var(--raised);
  color: var(--text);
}

.card-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 440px), 1fr));
  gap: 14px;
}

.card-grid.lone {
  grid-template-columns: minmax(0, 680px);
}

.fcard {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 16px 18px;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: var(--r-md);
  text-decoration: none;
  transition: border-color var(--t-fast), background-color var(--t-fast);
}

.fcard:hover {
  border-color: var(--line-strong);
  background: color-mix(in srgb, var(--raised) 50%, var(--panel));
}

.fcard:hover .row-chev {
  color: var(--text);
  transform: translateX(2px);
}

.fcard.off {
  opacity: 0.62;
}

.fcard-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.fcard-id {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.fcard-right {
  display: flex;
  align-items: center;
  gap: 8px;
}

.up {
  font-size: 12px;
}

.fcard-metrics {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px 16px;
}

.fm {
  display: flex;
  flex-direction: column;
  gap: 5px;
  min-width: 0;
}

.fm-top {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
  font-size: 12px;
}

.fm-top strong {
  font-size: 15px;
  font-weight: 600;
}

.fm-sub {
  font-size: 11px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.fbar {
  display: block;
  height: 5px;
  background: var(--line);
  border-radius: 999px;
  overflow: hidden;
}

.fbar i {
  display: block;
  height: 100%;
  border-radius: 999px;
  transition: width 280ms ease;
}

.fbar .cpu,
.bar .cpu {
  background: var(--cpu);
}

.fbar .ram,
.bar .ram {
  background: var(--ram);
}

.fbar .gpu,
.bar .gpu {
  background: var(--gpu);
}

.fbar .disk,
.bar .disk {
  background: var(--c4);
}

.fm.warn strong,
td.warn .val {
  color: var(--warn);
}

.fm.crit strong,
td.crit .val {
  color: var(--crit);
}

.fm.warn .fbar i,
td.warn .bar i {
  background: var(--warn);
}

.fm.crit .fbar i,
td.crit .bar i {
  background: var(--crit);
}

.fcard-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding-top: 10px;
  border-top: 1px solid var(--line);
  font-size: 12px;
  flex-wrap: wrap;
}

.foot-net {
  margin-left: auto;
}

.wrap {
  overflow-x: auto;
  border: 1px solid var(--line);
  border-radius: var(--r-md);
  background: var(--panel);
}

table {
  width: 100%;
  border-collapse: collapse;
  min-width: 720px;
}

th {
  text-align: left;
  font-weight: 500;
  font-size: 12px;
  color: var(--muted);
  padding: 10px 14px;
  border-bottom: 1px solid var(--line);
  cursor: pointer;
  user-select: none;
  white-space: nowrap;
  transition: color var(--t-fast);
}

th:hover {
  color: var(--text);
}

th.chev-col {
  width: 32px;
  cursor: default;
}

.th-in {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.th-in.end {
  justify-content: flex-end;
}

th.num,
td.num {
  text-align: right;
}

td {
  padding: 12px 14px;
  border-bottom: 1px solid var(--line);
  white-space: nowrap;
  font-size: 13px;
}

tbody tr {
  cursor: pointer;
  transition: background-color var(--t-fast);
}

tbody tr:hover {
  background: var(--raised);
}

tbody tr:last-child td {
  border-bottom: 0;
}

tr.off {
  opacity: 0.6;
}

.name-cell {
  display: flex;
  align-items: center;
  gap: 8px;
}

.machine-link {
  display: inline-flex;
  align-items: center;
  gap: 9px;
  text-decoration: none;
  font-weight: 600;
  font-size: 14px;
}

.mname {
  font-weight: 600;
  font-size: 15px;
}

.machine-link:hover .mname {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.tag {
  font-weight: 400;
  font-size: 11px;
  color: var(--muted);
  background: var(--raised);
  border: 1px solid var(--line);
  border-radius: 999px;
  padding: 1px 8px;
}

.pill {
  font-size: 11px;
  font-weight: 500;
  border-radius: 999px;
  padding: 1px 8px;
}

.pill.crit {
  color: var(--crit);
  background: var(--crit-soft);
}

.meter {
  display: inline-flex;
  align-items: center;
  justify-content: flex-end;
  gap: 9px;
}

.val {
  display: inline-block;
  min-width: 3.5ch;
  text-align: right;
  font-weight: 500;
}

.mount {
  font-size: 12px;
  min-width: 2.5ch;
  text-align: left;
}

.bar {
  display: inline-block;
  width: 68px;
  height: 5px;
  background: var(--line);
  border-radius: 999px;
  overflow: hidden;
}

.bar i {
  display: block;
  height: 100%;
  border-radius: 999px;
  transition: width 260ms ease;
}

.offline-note {
  text-align: left;
}

.chev-cell {
  text-align: right;
  padding-left: 4px;
}

.row-chev {
  color: var(--faint);
  transition: color var(--t-fast), transform var(--t-fast);
}

tbody tr:hover .row-chev {
  color: var(--text);
  transform: translateX(2px);
}

.mcard-off {
  margin: 0;
  font-size: 12px;
}

.empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  gap: 10px;
  padding: 56px 20px;
  background: var(--panel);
  border: 1px dashed var(--line-strong);
  border-radius: var(--r-md);
}

.empty.compact {
  padding: 36px 20px;
}

.empty-ic {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 40px;
  height: 40px;
  border-radius: 10px;
  background: var(--raised);
  color: var(--muted);
}

.empty h2 {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
}

.empty p {
  margin: 0 0 6px;
  max-width: 420px;
  font-size: 13px;
}

@media (max-width: 640px) {
  .desktop-seg {
    display: none;
  }
  .controls {
    width: 100%;
  }
  .search-box {
    flex: 1;
  }
  .search-box input {
    width: 100%;
  }
}
</style>
