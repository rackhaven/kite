<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import ChangePassword from './components/ChangePassword.vue'
import LoginView from './components/LoginView.vue'
import MachineDetail from './components/MachineDetail.vue'
import OverviewTable from './components/OverviewTable.vue'
import { api } from './lib/api'
import { nowSec } from './lib/clock'
import { formatAgo } from './lib/format'
import { useRoute } from './lib/router'
import { clearAuth, loadMachines, shouldRetryConnect, startStream, store } from './lib/store'

type Theme = 'dark' | 'light'

function initialTheme(): Theme {
  try {
    const saved = localStorage.getItem('kite.theme')
    if (saved === 'dark' || saved === 'light') return saved
  } catch {
    // storage blocked: fall back to the system setting
  }
  return window.matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark'
}

const theme = ref<Theme>(initialTheme())
document.documentElement.dataset.theme = theme.value

function toggleTheme() {
  theme.value = theme.value === 'dark' ? 'light' : 'dark'
  document.documentElement.dataset.theme = theme.value
  try {
    localStorage.setItem('kite.theme', theme.value)
  } catch {
    // ignore
  }
}

const route = useRoute()
const changingPassword = ref(false)
let stopStream: (() => void) | null = null
let retryTimer: ReturnType<typeof setTimeout> | undefined

async function connect() {
  stopStream?.()
  stopStream = null
  clearTimeout(retryTimer)
  try {
    store.session = await api.session()
    await loadMachines()
  } catch (e) {
    // A 401 already went to the login screen; anything else (hub restarting) is retried.
    if (shouldRetryConnect(e)) retryTimer = setTimeout(connect, 5000)
    return
  }
  stopStream = startStream()
}

onMounted(connect)
onUnmounted(() => {
  clearTimeout(retryTimer)
  stopStream?.()
})

async function logout() {
  await api.logout()
  stopStream?.()
  stopStream = null
  clearAuth()
  changingPassword.value = false
  window.location.hash = '/login'
}

const counts = computed(() => {
  const ms = Object.values(store.machines)
  return { total: ms.length, online: ms.filter((m) => m.online).length }
})
</script>

<template>
  <header class="top">
    <a href="#/" class="brand">Kite</a>
    <span v-if="route.name !== 'login' && store.session?.logged_in" class="conn" :class="{ live: store.connected }">
      {{ store.connected ? 'live' : 'reconnecting' }}
    </span>
    <span v-if="store.session?.user && route.name !== 'login'" class="who">
      <span class="muted">{{ store.session.user.name }}</span>
      <a href="#" @click.prevent="changingPassword = true">Change password</a>
      <a href="#" @click.prevent="logout">Sign out</a>
    </span>
    <button class="theme" :title="`Switch to ${theme === 'dark' ? 'light' : 'dark'} theme`" @click="toggleTheme">
      {{ theme === 'dark' ? 'Light' : 'Dark' }}
    </button>
  </header>

  <main class="main">
    <LoginView v-if="route.name === 'login'" :next="route.next" @logged-in="connect" />
    <template v-else-if="!store.session?.logged_in" />
    <OverviewTable v-else-if="route.name === 'overview'" />
    <MachineDetail v-else :key="route.machine" :name="route.machine" :range="route.range" />
  </main>

  <footer v-if="route.name !== 'login' && store.session?.logged_in" class="foot muted">
    <span>{{ counts.total }} machines · {{ counts.online }} online</span>
    <span v-if="store.lastUpdate"> · updated {{ formatAgo(nowSec - store.lastUpdate) }}</span>
    <span v-if="store.session?.version"> · hub {{ store.session.version }}</span>
  </footer>
  <ChangePassword v-if="changingPassword && store.session?.logged_in" @close="changingPassword = false" />
</template>

<style scoped>
.top { display: flex; align-items: center; gap: 12px; padding: 12px 16px; border-bottom: 1px solid var(--line); }
.brand { font-weight: 700; font-size: 16px; text-decoration: none; letter-spacing: 0.02em; }
.conn { font-size: 11px; color: var(--muted); border: 1px solid var(--line-strong); border-radius: 8px; padding: 1px 7px; }
.conn.live { color: var(--ok); border-color: color-mix(in srgb, var(--ok) 50%, transparent); }
.who { margin-left: auto; display: flex; gap: 12px; font-size: 12px; }
.who + .theme { margin-left: 0; }
.theme { margin-left: auto; font-size: 12px; }
.main { padding: 16px; max-width: 1400px; margin: 0 auto; }
.foot { max-width: 1400px; margin: 0 auto; padding: 0 16px 24px; font-size: 12px; display: flex; gap: 4px; flex-wrap: wrap; }
</style>
