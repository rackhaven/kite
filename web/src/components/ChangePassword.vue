<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import Icon from './Icon.vue'
import { api, HttpError } from '../lib/api'

const emit = defineEmits<{ close: [] }>()
const current = ref('')
const next = ref('')
const repeat = ref('')
const error = ref('')
const done = ref(false)
const busy = ref(false)
const MIN = 12

const charCount = computed(() => [...next.value].length)
const longEnough = computed(() => charCount.value >= MIN)
const matches = computed(() => repeat.value.length > 0 && next.value === repeat.value)
const canSubmit = computed(() => !busy.value && Boolean(current.value) && longEnough.value && matches.value)

async function submit() {
  error.value = ''
  if (!longEnough.value) {
    error.value = `The new password must be at least ${MIN} characters.`
    return
  }
  if (next.value !== repeat.value) {
    error.value = 'The new passwords do not match.'
    return
  }
  busy.value = true
  try {
    await api.changePassword(current.value, next.value)
    current.value = ''
    next.value = ''
    repeat.value = ''
    done.value = true
  } catch (e) {
    if (e instanceof HttpError && e.status === 401) error.value = 'The current password is wrong.'
    else if (e instanceof HttpError && e.status === 429) error.value = 'Too many attempts; try again later.'
    else if (e instanceof HttpError && e.status === 400) error.value = e.message
    else error.value = 'Could not reach the hub.'
  } finally {
    busy.value = false
  }
}

function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') emit('close')
}
onMounted(() => window.addEventListener('keydown', onKey))
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))

let downOnBackdrop = false
const onDown = (e: MouseEvent) => (downOnBackdrop = e.target === e.currentTarget)
const onUp = (e: MouseEvent) => {
  if (downOnBackdrop && e.target === e.currentTarget) emit('close')
  downOnBackdrop = false
}
</script>

<template>
  <div class="backdrop" @mousedown="onDown" @mouseup="onUp">
    <form class="modal" role="dialog" aria-modal="true" aria-label="Change password" @submit.prevent="submit">
      <header class="head">
        <h2>Change password</h2>
        <button type="button" class="btn-ghost btn-icon" aria-label="Close" @click="emit('close')">
          <Icon name="close" :size="16" />
        </button>
      </header>

      <template v-if="!done">
        <div class="field">
          <label for="cp-cur">Current password</label>
          <input id="cp-cur" v-model="current" type="password" autocomplete="current-password" autofocus />
        </div>

        <div class="field">
          <label for="cp-new">New password</label>
          <input id="cp-new" v-model="next" type="password" autocomplete="new-password" />
        </div>

        <div class="field">
          <label for="cp-rep">Confirm new password</label>
          <input id="cp-rep" v-model="repeat" type="password" autocomplete="new-password" />
        </div>

        <div class="checks num">
          <span class="chk" :class="{ ok: longEnough }">
            <Icon name="check" :size="13" />
            <span>At least {{ MIN }} characters ({{ Math.min(charCount, MIN) }}/{{ MIN }})</span>
          </span>
          <span class="chk" :class="{ ok: matches }">
            <Icon name="check" :size="13" />
            <span>Passwords match</span>
          </span>
        </div>

        <p v-if="error" class="err" role="alert">
          <Icon name="alert" :size="14" />
          <span>{{ error }}</span>
        </p>

        <div class="actions">
          <button type="button" @click="emit('close')">Cancel</button>
          <button type="submit" class="btn-primary" :disabled="!canSubmit">
            {{ busy ? 'Updating…' : 'Update password' }}
          </button>
        </div>
      </template>

      <template v-else>
        <p class="ok-box">
          <Icon name="check" :size="15" />
          <span>Password changed. Your other devices have been signed out.</span>
        </p>
        <div class="actions">
          <button type="button" class="btn-primary" @click="emit('close')">Done</button>
        </div>
      </template>
    </form>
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
  padding: 8vh 16px;
  z-index: 40;
  animation: kite-fade-in 120ms ease-out;
}

.modal {
  width: min(400px, 100%);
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
}

h2 {
  font-size: 16px;
  font-weight: 600;
  margin: 0;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

label {
  font-size: 13px;
  font-weight: 500;
  color: var(--muted);
}

input {
  width: 100%;
}

.checks {
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: 12px;
  color: var(--faint);
}

.chk {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  transition: color var(--t-fast);
}

.chk.ok {
  color: var(--ok);
}

.actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 4px;
}

.err {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  padding: 9px 11px;
  font-size: 13px;
  color: var(--crit);
  background: var(--crit-soft);
  border-radius: var(--r-sm);
}

.ok-box {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin: 0;
  padding: 10px 12px;
  font-size: 13px;
  color: var(--ok);
  background: var(--ok-soft);
  border-radius: var(--r-sm);
}
</style>
