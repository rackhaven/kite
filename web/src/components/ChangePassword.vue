<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { api, HttpError } from '../lib/api'

const emit = defineEmits<{ close: [] }>()
const current = ref('')
const next = ref('')
const repeat = ref('')
const error = ref('')
const done = ref(false)
const busy = ref(false)
const MIN = 12

async function submit() {
  error.value = ''
  if ([...next.value].length < MIN) {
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
    done.value = true
  } catch (e) {
    if (e instanceof HttpError && e.status === 401) error.value = 'The current password is wrong.'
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

// Close only when a click both starts and ends on the backdrop, so selecting
// text in a field and releasing outside does not close the pop-up.
let downOnBackdrop = false
const onDown = (e: MouseEvent) => (downOnBackdrop = e.target === e.currentTarget)
const onUp = (e: MouseEvent) => {
  if (downOnBackdrop && e.target === e.currentTarget) emit('close')
}
</script>

<template>
  <div class="backdrop" @mousedown="onDown" @mouseup="onUp">
    <form class="modal" role="dialog" aria-label="Change password" @submit.prevent="submit">
      <header>
        <h2>Change password</h2>
        <button type="button" class="close" aria-label="Close" @click="emit('close')">✕</button>
      </header>
      <template v-if="!done">
        <label for="cp-cur" class="muted">Current password</label>
        <input id="cp-cur" v-model="current" type="password" autocomplete="current-password" autofocus />
        <label for="cp-new" class="muted">New password (at least {{ MIN }} characters)</label>
        <input id="cp-new" v-model="next" type="password" autocomplete="new-password" />
        <label for="cp-rep" class="muted">Repeat the new password</label>
        <input id="cp-rep" v-model="repeat" type="password" autocomplete="new-password" />
        <button type="submit" :disabled="busy || !current || !next || !repeat">Change password</button>
        <p v-if="error" class="err">{{ error }}</p>
      </template>
      <template v-else>
        <p class="ok">Password changed. Your other devices have been signed out.</p>
        <button type="button" @click="emit('close')">Done</button>
      </template>
    </form>
  </div>
</template>

<style scoped>
.backdrop { position: fixed; inset: 0; background: color-mix(in srgb, #000 55%, transparent); display: flex; align-items: flex-start; justify-content: center; padding: 8vh 16px; z-index: 10; }
.modal { width: min(380px, 100%); display: flex; flex-direction: column; gap: 8px; background: var(--panel); border: 1px solid var(--line-strong); border-radius: 10px; padding: 16px 18px; box-shadow: 0 12px 40px #0006; }
header { display: flex; align-items: center; margin-bottom: 4px; }
h2 { font-size: 16px; margin: 0; }
.close { margin-left: auto; border: 0; background: none; font-size: 16px; }
label { font-size: 13px; }
input { font: inherit; color: var(--text); background: var(--bg); border: 1px solid var(--line-strong); border-radius: 6px; padding: 8px 10px; }
.err { color: var(--crit); margin: 0; font-size: 13px; }
.ok { color: var(--ok); margin: 0; font-size: 13px; }
</style>
