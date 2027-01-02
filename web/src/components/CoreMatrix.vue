<script setup lang="ts">
import { computed } from 'vue'
import { level } from '../lib/overview'

const props = defineProps<{ cores: number[] }>()

const cols = computed(() => {
  const n = props.cores.length
  if (n <= 4) return n
  if (n <= 8) return 4
  if (n <= 16) return 8
  return 8
})

const widthPct = (v: number) => `${Math.max(2, Math.min(100, v))}%`
</script>

<template>
  <div class="matrix" :style="{ '--mcols': cols }">
    <div v-for="(pct, i) in cores" :key="i" class="core" :class="level(pct)">
      <div class="core-top num">
        <span class="cid">C{{ i }}</span>
        <span class="cval">{{ Math.round(pct) }}%</span>
      </div>
      <div class="track">
        <i class="fill" :style="{ width: widthPct(pct) }"></i>
      </div>
    </div>
  </div>
</template>

<style scoped>
.matrix {
  display: grid;
  grid-template-columns: repeat(var(--mcols, 4), minmax(0, 1fr));
  gap: 8px;
}

.core {
  display: flex;
  flex-direction: column;
  gap: 5px;
  padding: 7px 9px;
  background: var(--bg);
  border: 1px solid var(--line);
  border-radius: var(--r-sm);
}

.core-top {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 6px;
  font-size: 11px;
}

.cid {
  color: var(--faint);
  font-weight: 500;
}

.cval {
  font-weight: 600;
  color: var(--text);
}

.core.warn .cval {
  color: var(--warn);
}

.core.crit .cval {
  color: var(--crit);
}

.track {
  height: 4px;
  background: var(--line);
  border-radius: 999px;
  overflow: hidden;
}

.fill {
  display: block;
  height: 100%;
  background: var(--cpu);
  border-radius: 999px;
  transition: width 300ms ease, background-color 200ms ease;
}

.core.warn .fill {
  background: var(--warn);
}

.core.crit .fill {
  background: var(--crit);
}

@media (max-width: 720px) {
  .matrix {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
