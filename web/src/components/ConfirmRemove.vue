<script setup lang="ts">
import { onBeforeUnmount, onMounted } from 'vue'
import Icon from './Icon.vue'

defineProps<{ name: string; busy?: boolean }>()
const emit = defineEmits<{ cancel: []; confirm: [] }>()

function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') emit('cancel')
}

onMounted(() => window.addEventListener('keydown', onKey))
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))

let downOnBackdrop = false
const onDown = (e: MouseEvent) => (downOnBackdrop = e.target === e.currentTarget)
const onUp = (e: MouseEvent) => {
  if (downOnBackdrop && e.target === e.currentTarget) emit('cancel')
  downOnBackdrop = false
}
</script>

<template>
  <div class="backdrop" @mousedown="onDown" @mouseup="onUp">
    <div class="modal" role="alertdialog" aria-modal="true" :aria-label="`Remove ${name}`">
      <header class="head">
        <div class="title-wrap">
          <span class="warn-ic"><Icon name="alert" :size="16" /></span>
          <h2>Remove {{ name }}?</h2>
        </div>
        <button class="btn-ghost btn-icon" aria-label="Close" @click="emit('cancel')">
          <Icon name="close" :size="16" />
        </button>
      </header>

      <p class="body muted">
        This permanently deletes <strong class="em">{{ name }}</strong> and all of its stored metric history from the hub. If the agent is still running on that host, it will reappear on its next sample.
      </p>

      <div class="actions">
        <button :disabled="busy" @click="emit('cancel')">Cancel</button>
        <button class="btn-danger-solid" :disabled="busy" @click="emit('confirm')">
          <Icon name="trash" :size="14" />
          <span>{{ busy ? 'Removing…' : 'Remove machine' }}</span>
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.backdrop {
  position: fixed;
  inset: 0;
  background: var(--overlay);
  display: flex;
  align-items: flex-start;
  justify-content: center;
  padding: 12vh 16px;
  z-index: 40;
  animation: kite-fade-in 120ms ease-out;
}

.modal {
  width: min(440px, 100%);
  display: flex;
  flex-direction: column;
  gap: 14px;
  background: var(--panel);
  border-radius: var(--r-lg);
  padding: 20px 22px;
  box-shadow: var(--shadow-float);
  animation: kite-dialog-in 140ms ease-out;
}

.head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.title-wrap {
  display: flex;
  align-items: center;
  gap: 10px;
}

.warn-ic {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  border-radius: 8px;
  background: var(--crit-soft);
  color: var(--crit);
  flex: none;
}

h2 {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
}

.body {
  margin: 0;
  font-size: 13px;
  line-height: 1.5;
}

.em {
  color: var(--text);
  font-weight: 600;
}

.actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 4px;
}
</style>
