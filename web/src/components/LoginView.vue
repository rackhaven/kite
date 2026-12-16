<script setup lang="ts">
import { ref } from 'vue'
import { api, HttpError } from '../lib/api'
import { go } from '../lib/router'
import { firstAdminCommand, loginError } from '../lib/session'
import { loadMachines, store } from '../lib/store'

const props = defineProps<{ next: string }>()
const emit = defineEmits<{ loggedIn: [] }>()
const username = ref('')
const password = ref('')
const error = ref('')
const busy = ref(false)

async function submit() {
  busy.value = true
  error.value = ''
  try {
    await api.login(username.value, password.value)
    store.session = await api.session()
    await loadMachines()
    emit('loggedIn')
    go(props.next || '#/')
  } catch (e) {
    error.value = loginError(e instanceof HttpError ? e.status : 0)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div v-if="store.session && !store.session.accounts_exist" class="login">
    <h1>Kite</h1>
    <p>This hub has no accounts yet. On the server, run:</p>
    <pre class="cmd">{{ firstAdminCommand }}</pre>
    <p class="muted small">It prints a password for the new admin. Then reload this page.</p>
  </div>
  <form v-else class="login" @submit.prevent="submit">
    <h1>Kite</h1>
    <label for="user" class="muted">Username</label>
    <input id="user" v-model="username" type="text" autocomplete="username" autocapitalize="none" spellcheck="false" autofocus />
    <label for="pw" class="muted">Password</label>
    <input id="pw" v-model="password" type="password" autocomplete="current-password" />
    <button type="submit" :disabled="busy || !username || !password">Sign in</button>
    <p v-if="error" class="err">{{ error }}</p>
  </form>
</template>

<style scoped>
.login { max-width: 360px; margin: 12vh auto; display: flex; flex-direction: column; gap: 10px; padding: 24px; background: var(--panel); border: 1px solid var(--line); border-radius: 10px; }
h1 { margin: 0 0 8px; font-size: 20px; }
p { margin: 0; }
input { font: inherit; color: var(--text); background: var(--bg); border: 1px solid var(--line-strong); border-radius: 6px; padding: 8px 10px; }
.cmd { background: var(--bg); border: 1px solid var(--line-strong); border-radius: 6px; padding: 10px 12px; font-size: 12px; white-space: pre-wrap; overflow-wrap: anywhere; margin: 0; }
.small { font-size: 12px; }
.err { color: var(--crit); margin: 0; }
</style>
