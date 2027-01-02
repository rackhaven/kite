<script setup lang="ts">
import { ref } from 'vue'
import Icon from './Icon.vue'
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
const copied = ref(false)

async function copySetup() {
  try {
    await navigator.clipboard.writeText(firstAdminCommand)
    copied.value = true
    setTimeout(() => (copied.value = false), 2000)
  } catch {
  }
}

async function submit() {
  busy.value = true
  error.value = ''
  try {
    await api.login(username.value, password.value)
    password.value = ''
    store.session = await api.session()
    await loadMachines()
    emit('loggedIn')
    go(props.next.startsWith('#/') ? props.next : '#/')
  } catch (e) {
    error.value = loginError(e instanceof HttpError ? e.status : 0)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div v-if="store.session && !store.session.accounts_exist" class="login">
    <div class="login-head">
      <h1>Create first admin</h1>
      <p class="muted sub">This hub has no accounts yet. Run this command on the server, then reload.</p>
    </div>
    <div class="cmd-wrap">
      <div class="cmd-bar">
        <span class="muted">Server command</span>
        <button type="button" class="copy-btn" @click="copySetup">
          <Icon :name="copied ? 'check' : 'copy'" :size="13" />
          <span>{{ copied ? 'Copied' : 'Copy' }}</span>
        </button>
      </div>
      <pre class="cmd mono">{{ firstAdminCommand }}</pre>
    </div>
    <p class="muted small">The command prints a password for the new admin account.</p>
  </div>

  <form v-else class="login" @submit.prevent="submit">
    <div class="login-head">
      <h1>Sign in</h1>
      <p class="muted sub">Access your Kite monitoring hub</p>
    </div>

    <div class="field">
      <label for="user">Username</label>
      <input
        id="user"
        v-model="username"
        type="text"
        autocomplete="username"
        autocapitalize="none"
        spellcheck="false"
        placeholder="admin"
        autofocus
      />
    </div>

    <div class="field">
      <label for="pw">Password</label>
      <input
        id="pw"
        v-model="password"
        type="password"
        autocomplete="current-password"
        placeholder="Enter password"
      />
    </div>

    <p v-if="error" class="err" role="alert">
      <Icon name="alert" :size="14" />
      <span>{{ error }}</span>
    </p>

    <button type="submit" class="btn-primary submit" :disabled="busy || !username.trim() || !password">
      {{ busy ? 'Signing in…' : 'Sign in' }}
    </button>
  </form>
</template>

<style scoped>
.login {
  max-width: 380px;
  margin: 10vh auto;
  display: flex;
  flex-direction: column;
  gap: 16px;
  padding: 28px 24px 24px;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: var(--r-lg);
}

.login-head {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin-bottom: 4px;
}

h1 {
  margin: 0;
  font-size: 20px;
  font-weight: 600;
  letter-spacing: -0.015em;
}

.sub {
  margin: 0;
  font-size: 13px;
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
  height: 38px;
}

.submit {
  width: 100%;
  height: 38px;
  margin-top: 4px;
  font-size: 14px;
}

.cmd-wrap {
  border: 1px solid var(--line-strong);
  border-radius: var(--r-sm);
  background: var(--bg);
  overflow: hidden;
}

.cmd-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 6px 8px 6px 12px;
  border-bottom: 1px solid var(--line);
  font-size: 12px;
}

.copy-btn {
  height: 26px;
  padding: 0 8px;
  font-size: 12px;
}

.cmd {
  padding: 12px;
  font-size: 12px;
  line-height: 1.5;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  margin: 0;
}

.small {
  margin: 0;
  font-size: 12px;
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
</style>
