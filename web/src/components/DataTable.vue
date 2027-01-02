<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import Icon from './Icon.vue'
import { level } from '../lib/overview'

export type Tone = 'ok' | 'warn' | 'crit' | 'muted'

export interface Column {
  key: string
  label: string
  format?: (v: any, row: Record<string, any>) => string
  numeric?: boolean
  mono?: boolean
  bar?: string
  barThreshold?: boolean
  status?: (v: any, row: Record<string, any>) => Tone
}

const props = defineProps<{
  columns: Column[]
  rows: Record<string, any>[]
  dim?: (row: Record<string, any>) => boolean
  initialSort?: string
  maxRows?: number
  resetKey?: string
  emptyText?: string
}>()

const sortKey = ref(props.initialSort ?? props.columns[0]?.key)
const asc = ref(true)

function sortBy(key: string) {
  if (sortKey.value === key) asc.value = !asc.value
  else {
    sortKey.value = key
    asc.value = !props.columns.find((c) => c.key === key)?.numeric
  }
}

function ariaSort(key: string): 'ascending' | 'descending' | 'none' {
  if (sortKey.value !== key) return 'none'
  return asc.value ? 'ascending' : 'descending'
}

const shown = ref(props.maxRows ?? 0)
watch(
  () => props.resetKey,
  () => (shown.value = props.maxRows ?? 0),
)

const sorted = computed(() => {
  const k = sortKey.value
  if (!k) return props.rows
  const dir = asc.value ? 1 : -1
  return [...props.rows].sort((a, b) => {
    const x = a[k]
    const y = b[k]
    if (x === y) return 0
    if (x === undefined || x === null) return 1
    if (y === undefined || y === null) return -1
    return (typeof x === 'number' && typeof y === 'number' ? x - y : String(x).localeCompare(String(y))) * dir
  })
})

const visible = computed(() => (shown.value > 0 ? sorted.value.slice(0, shown.value) : sorted.value))
const hidden = computed(() => sorted.value.length - visible.value.length)
const initial = computed(() => props.maxRows ?? 0)
const step = computed(() => Math.max(initial.value, 25))
const canLess = computed(() => initial.value > 0 && visible.value.length > initial.value)

function showMore() {
  shown.value = Math.min(sorted.value.length, visible.value.length + step.value)
}
function showAll() {
  shown.value = sorted.value.length
}
function showLess() {
  shown.value = Math.max(initial.value, visible.value.length - step.value)
}

const cell = (c: Column, row: Record<string, any>) => {
  const v = c.format ? c.format(row[c.key], row) : String(row[c.key] ?? '')
  return v === '' ? '—' : v
}

function barTone(c: Column, row: Record<string, any>): string {
  if (!c.bar || !c.barThreshold) return 'ok'
  return level(row[c.bar])
}
</script>

<template>
  <div class="wrap">
    <p v-if="sorted.length === 0" class="empty muted">{{ emptyText ?? 'No entries.' }}</p>
    <table v-else>
      <thead>
        <tr>
          <th
            v-for="c in columns"
            :key="c.key"
            :class="{ num: c.numeric }"
            :aria-sort="ariaSort(c.key)"
            @click="sortBy(c.key)"
          >
            <span class="th-in" :class="{ end: c.numeric }">
              <span>{{ c.label }}</span>
              <Icon v-if="sortKey === c.key" :name="asc ? 'sort-asc' : 'sort-desc'" :size="13" />
            </span>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="(row, i) in visible" :key="i" :class="{ dim: dim?.(row) }">
          <td v-for="c in columns" :key="c.key" :class="{ num: c.numeric, mono: c.mono }">
            <template v-if="c.status">
              <span class="st" :class="c.status(row[c.key], row)">
                <i class="st-dot"></i>
                <span>{{ cell(c, row) }}</span>
              </span>
            </template>
            <template v-else-if="c.bar">
              <div class="bar-cell" :class="barTone(c, row)">
                <span class="bar"><i :style="{ width: `${Math.max(0, Math.min(100, row[c.bar] ?? 0))}%` }"></i></span>
                <span class="bar-val">{{ cell(c, row) }}</span>
              </div>
            </template>
            <template v-else>
              <span :class="{ faint: cell(c, row) === '—' }">{{ cell(c, row) }}</span>
            </template>
          </td>
        </tr>
      </tbody>
    </table>

    <div v-if="hidden > 0 || canLess" class="more">
      <div class="more-actions">
        <button v-if="hidden > 0" @click="showMore">Show more</button>
        <button v-if="hidden > 0" class="btn-ghost" @click="showAll">Show all</button>
        <button v-if="canLess" class="btn-ghost" @click="showLess">Show less</button>
      </div>
      <span class="muted num">{{ visible.length }} of {{ sorted.length }}</span>
    </div>
  </div>
</template>

<style scoped>
.wrap {
  overflow-x: auto;
}

.empty {
  margin: 0;
  padding: 18px 4px 6px;
  font-size: 13px;
}

table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}

th {
  text-align: left;
  font-weight: 500;
  font-size: 12px;
  color: var(--muted);
  padding: 8px 10px;
  border-bottom: 1px solid var(--line);
  cursor: pointer;
  user-select: none;
  white-space: nowrap;
  transition: color var(--t-fast);
}

th:hover {
  color: var(--text);
}

th:first-child,
td:first-child {
  padding-left: 2px;
}

th:last-child,
td:last-child {
  padding-right: 2px;
}

.th-in {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.th-in.end {
  justify-content: flex-end;
}

td {
  padding: 8px 10px;
  border-bottom: 1px solid var(--line);
  white-space: nowrap;
}

tbody tr:last-child td {
  border-bottom: 0;
}

tbody tr:hover {
  background: color-mix(in srgb, var(--raised) 70%, transparent);
}

.num {
  text-align: right;
  font-variant-numeric: tabular-nums;
}

tr.dim {
  opacity: 0.58;
}

.st {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  font-weight: 500;
  padding: 1px 8px;
  border-radius: 999px;
}

.st-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
}

.st.ok {
  color: var(--ok);
  background: var(--ok-soft);
}

.st.warn {
  color: var(--warn);
  background: var(--warn-soft);
}

.st.crit {
  color: var(--crit);
  background: var(--crit-soft);
}

.st.muted {
  color: var(--muted);
  background: var(--raised);
}

.bar-cell {
  display: inline-flex;
  align-items: center;
  justify-content: flex-end;
  gap: 9px;
}

.bar {
  display: inline-block;
  width: 72px;
  height: 5px;
  background: var(--line);
  border-radius: 999px;
  overflow: hidden;
}

.bar i {
  display: block;
  height: 100%;
  border-radius: 999px;
  background: var(--cpu);
  transition: width 260ms ease;
}

.bar-cell.warn .bar i {
  background: var(--warn);
}

.bar-cell.crit .bar i {
  background: var(--crit);
}

.bar-cell.warn .bar-val {
  color: var(--warn);
}

.bar-cell.crit .bar-val {
  color: var(--crit);
}

.more {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding-top: 10px;
  margin-top: 4px;
  border-top: 1px solid var(--line);
  font-size: 12px;
}

.more-actions {
  display: flex;
  align-items: center;
  gap: 6px;
}

.more button {
  height: 28px;
  font-size: 12px;
  padding: 0 10px;
}
</style>
