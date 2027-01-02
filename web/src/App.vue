<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import ChangePassword from './components/ChangePassword.vue'
import Icon from './components/Icon.vue'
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
  }
}

const route = useRoute()
const changingPassword = ref(false)
const menuOpen = ref(false)
const menuEl = ref<HTMLElement>()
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
    if (shouldRetryConnect(e)) retryTimer = setTimeout(connect, 5000)
    return
  }
  stopStream = startStream()
}

function onDocClick(e: MouseEvent) {
  if (menuOpen.value && menuEl.value && !menuEl.value.contains(e.target as Node)) {
    menuOpen.value = false
  }
}

function onDocKey(e: KeyboardEvent) {
  if (e.key === 'Escape' && menuOpen.value) menuOpen.value = false
}

onMounted(() => {
  connect()
  document.addEventListener('click', onDocClick)
  document.addEventListener('keydown', onDocKey)
})

onUnmounted(() => {
  clearTimeout(retryTimer)
  stopStream?.()
  document.removeEventListener('click', onDocClick)
  document.removeEventListener('keydown', onDocKey)
})

async function logout() {
  menuOpen.value = false
  try {
    await api.logout()
  } catch {
  } finally {
    stopStream?.()
    stopStream = null
    clearAuth()
    changingPassword.value = false
    window.location.hash = '/login'
  }
}

function openPasswordModal() {
  menuOpen.value = false
  changingPassword.value = true
}

const counts = computed(() => {
  const ms = Object.values(store.machines)
  return { total: ms.length, online: ms.filter((m) => m.online).length }
})

const loggedIn = computed(() => route.value.name !== 'login' && Boolean(store.session?.logged_in))
</script>

<template>
  <header class="top">
    <div class="top-inner">
      <div class="left">
        <a href="#/" class="brand">Kite</a>
        <span v-if="loggedIn" class="conn" :class="{ live: store.connected }">
          <i class="conn-dot"></i>
          {{ store.connected ? 'Live' : 'Reconnecting' }}
        </span>
      </div>

      <div class="right">
        <button
          class="btn-ghost btn-icon"
          :title="`Switch to ${theme === 'dark' ? 'light' : 'dark'} theme`"
          :aria-label="`Switch to ${theme === 'dark' ? 'light' : 'dark'} theme`"
          @click="toggleTheme"
        >
          <Icon :name="theme === 'dark' ? 'sun' : 'moon'" :size="16" />
        </button>

        <div v-if="store.session?.user && route.name !== 'login'" ref="menuEl" class="account">
          <button
            class="account-btn"
            :aria-expanded="menuOpen"
            aria-haspopup="menu"
            @click="menuOpen = !menuOpen"
          >
            <Icon name="user" :size="14" />
            <span class="account-name">{{ store.session.user.name }}</span>
            <Icon name="chevron-down" :size="13" class="chev" :class="{ open: menuOpen }" />
          </button>

          <div v-if="menuOpen" class="menu" role="menu">
            <div class="menu-head">
              <span class="menu-user">{{ store.session.user.name }}</span>
              <span class="role-pill">{{ store.session.user.role }}</span>
            </div>
            <div class="menu-sep"></div>
            <button class="menu-item" role="menuitem" @click="openPasswordModal">
              <Icon name="key" :size="14" />
              <span>Change password</span>
            </button>
            <button class="menu-item danger" role="menuitem" @click="logout">
              <Icon name="logout" :size="14" />
              <span>Sign out</span>
            </button>
          </div>
        </div>
      </div>
    </div>
  </header>

  <main class="main">
    <LoginView v-if="route.name === 'login'" :next="route.next" @logged-in="connect" />
    <div v-else-if="!store.session?.logged_in" class="boot">
      <span class="boot-dot"></span>
      <span class="muted">Connecting to hub…</span>
    </div>
    <OverviewTable v-else-if="route.name === 'overview'" />
    <MachineDetail v-else :key="route.machine" :name="route.machine" :range="route.range" />
  </main>

  <footer v-if="loggedIn" class="foot muted num">
    <span>{{ counts.online }} of {{ counts.total }} {{ counts.total === 1 ? 'machine' : 'machines' }} online</span>
    <span v-if="store.lastUpdate" class="sep">·</span>
    <span v-if="store.lastUpdate">Updated {{ formatAgo(nowSec - store.lastUpdate) }}</span>
    <span v-if="store.session?.version" class="sep">·</span>
    <span v-if="store.session?.version">Hub {{ store.session.version }}</span>
  </footer>

  <ChangePassword v-if="changingPassword && store.session?.logged_in" @close="changingPassword = false" />
</template>

<style scoped>
.top {
  position: sticky;
  top: 0;
  z-index: 20;
  background: var(--bg);
  border-bottom: 1px solid var(--line);
}

.top-inner {
  max-width: 1400px;
  margin: 0 auto;
  height: 52px;
  padding: 0 20px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.left,
.right {
  display: flex;
  align-items: center;
  gap: 10px;
}

.brand {
  font-weight: 600;
  font-size: 16px;
  letter-spacing: -0.015em;
  text-decoration: none;
}

.conn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  font-weight: 500;
  color: var(--warn);
}

.conn-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
  animation: kite-pulse 1.4s ease-in-out infinite;
}

.conn.live {
  color: var(--muted);
}

.conn.live .conn-dot {
  background: var(--ok);
  animation: none;
}

.account {
  position: relative;
}

.account-btn {
  padding: 0 10px;
  gap: 6px;
}

.account-name {
  max-width: 140px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.chev {
  color: var(--muted);
  transition: transform var(--t-fast);
}

.chev.open {
  transform: rotate(180deg);
}

.menu {
  position: absolute;
  top: calc(100% + 6px);
  right: 0;
  min-width: 196px;
  padding: 6px;
  background: var(--panel);
  border-radius: var(--r-md);
  box-shadow: var(--shadow-float);
  animation: kite-dialog-in 130ms ease-out;
  z-index: 30;
}

.menu-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 6px 8px;
}

.menu-user {
  font-size: 13px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
}

.role-pill {
  font-size: 11px;
  font-weight: 500;
  color: var(--muted);
  background: var(--raised);
  border: 1px solid var(--line);
  border-radius: 999px;
  padding: 1px 7px;
  text-transform: capitalize;
}

.menu-sep {
  height: 1px;
  background: var(--line);
  margin: 4px 0;
}

.menu-item {
  width: 100%;
  justify-content: flex-start;
  gap: 8px;
  height: 32px;
  padding: 0 8px;
  border: 0;
  background: transparent;
  color: var(--text);
  font-weight: 400;
}

.menu-item:hover:not(:disabled) {
  background: var(--raised);
  border-color: transparent;
}

.menu-item.danger {
  color: var(--crit);
}

.menu-item.danger:hover:not(:disabled) {
  background: var(--crit-soft);
}

.main {
  padding: 20px;
  max-width: 1400px;
  margin: 0 auto;
}

.boot {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 96px 16px;
  font-size: 13px;
}

.boot-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--cpu);
  animation: kite-pulse 1.2s ease-in-out infinite;
}

.foot {
  max-width: 1400px;
  margin: 0 auto;
  padding: 4px 20px 28px;
  font-size: 12px;
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.sep {
  color: var(--line-strong);
}

@media (max-width: 640px) {
  .top-inner {
    padding: 0 14px;
  }
  .main {
    padding: 14px;
  }
  .foot {
    padding: 4px 14px 24px;
  }
  .account-name {
    display: none;
  }
}
</style>
