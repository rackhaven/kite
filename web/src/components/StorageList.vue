<script setup lang="ts">
import { formatBytes, formatRate } from '../lib/format'
import { level } from '../lib/overview'
import type { Disk } from '../lib/types'

defineProps<{
  disks: Disk[]
  selectedMount?: string
  selectable?: boolean
}>()

const emit = defineEmits<{ select: [mount: string] }>()

function pctOf(d: Disk): number {
  return d.total_bytes > 0 ? (d.used_bytes / d.total_bytes) * 100 : 0
}
</script>

<template>
  <div class="disks">
    <div
      v-for="d in disks"
      :key="d.mount"
      class="disk"
      :class="[level(pctOf(d)), { active: selectedMount === d.mount, clickable: selectable }]"
      @click="selectable && emit('select', d.mount)"
    >
      <div class="disk-top">
        <div class="disk-id">
          <span class="mount mono">{{ d.mount }}</span>
          <span v-if="d.fs_type" class="fs">{{ d.fs_type }}</span>
          <span v-if="d.device && d.device !== d.mount" class="dev mono faint">{{ d.device }}</span>
        </div>
        <div class="disk-nums num">
          <span class="used muted">{{ formatBytes(d.used_bytes) }} / {{ formatBytes(d.total_bytes) }}</span>
          <strong class="pct">{{ Math.round(pctOf(d)) }}%</strong>
        </div>
      </div>

      <div class="bar">
        <i :style="{ width: `${Math.max(1, Math.min(100, pctOf(d)))}%` }"></i>
      </div>

      <div v-if="d.read_bps !== undefined || d.write_bps !== undefined" class="io num muted">
        <span>Read <strong class="io-val">{{ formatRate(d.read_bps ?? 0) }}</strong></span>
        <span class="faint">·</span>
        <span>Write <strong class="io-val">{{ formatRate(d.write_bps ?? 0) }}</strong></span>
        <span class="free muted">{{ formatBytes(Math.max(0, d.total_bytes - d.used_bytes)) }} free</span>
      </div>
    </div>
  </div>
</template>

<style scoped>
.disks {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.disk {
  display: flex;
  flex-direction: column;
  gap: 7px;
  padding: 10px 12px;
  background: var(--bg);
  border: 1px solid var(--line);
  border-radius: 8px;
  transition: border-color var(--t-fast), background-color var(--t-fast);
}

.disk.clickable {
  cursor: pointer;
}

.disk.clickable:hover {
  border-color: var(--line-strong);
}

.disk.active {
  border-color: var(--cpu);
  background: color-mix(in srgb, var(--cpu) 6%, var(--bg));
}

.disk-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.disk-id {
  display: flex;
  align-items: center;
  gap: 7px;
}

.mount {
  font-size: 13px;
  font-weight: 600;
}

.fs {
  font-size: 10px;
  font-weight: 500;
  color: var(--muted);
  background: var(--raised);
  border: 1px solid var(--line);
  border-radius: 4px;
  padding: 1px 5px;
}

.dev {
  font-size: 11px;
}

.disk-nums {
  display: flex;
  align-items: baseline;
  gap: 8px;
  font-size: 12px;
}

.pct {
  font-size: 13px;
  font-weight: 600;
}

.disk.warn .pct {
  color: var(--warn);
}

.disk.crit .pct {
  color: var(--crit);
}

.bar {
  height: 6px;
  background: var(--line);
  border-radius: 999px;
  overflow: hidden;
}

.bar i {
  display: block;
  height: 100%;
  background: var(--ram);
  border-radius: 999px;
  transition: width 300ms ease;
}

.disk.warn .bar i {
  background: var(--warn);
}

.disk.crit .bar i {
  background: var(--crit);
}

.io {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 11px;
  flex-wrap: wrap;
}

.io-val {
  font-weight: 500;
  color: var(--text);
}

.free {
  margin-left: auto;
}
</style>
