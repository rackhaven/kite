<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import Icon from './Icon.vue'
import { api } from '../lib/api'
import {
  defaultHub,
  dockerCommand,
  hubAddressWarning,
  hubUsable,
  linuxCommand,
  machineNameError,
  noDownloadsMessage,
  reportStatus,
  windowsCommand,
  type InstallInfo,
} from '../lib/install'
import { machinePath } from '../lib/router'
import { store } from '../lib/store'

const emit = defineEmits<{ close: [] }>()

type Tab = 'linux' | 'windows' | 'docker'
const tab = ref<Tab>('linux')
const name = ref('')
const hub = ref(defaultHub(window.location))
const info = ref<InstallInfo | null>(null)
const error = ref('')
const copyLabel = ref('Copy')
const copied = ref(false)
let openedAt = 0
let onlineAtOpen: string[] = []

onMounted(async () => {
  window.addEventListener('keydown', onKey)
  try {
    info.value = await api.installInfo()
  } catch {
    error.value = 'Could not load install details from the hub.'
  }
  openedAt = store.lastUpdate
  onlineAtOpen = Object.values(store.machines)
    .filter((m) => m.online)
    .map((m) => m.name)
})
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))

function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') emit('close')
}

const warning = computed(() => hubAddressWarning(hub.value))
const nameError = computed(() => machineNameError(name.value))
const command = computed(() => {
  if (!info.value || !hubUsable(hub.value) || nameError.value) return ''
  const build = { linux: linuxCommand, windows: windowsCommand, docker: dockerCommand }[tab.value]
  return build(hub.value, info.value.token, name.value)
})
const hint = computed(
  () =>
    ({
      linux: 'Run on the new machine. Installs to /usr/local/bin with a systemd service; root lets it read CPU power.',
      windows: 'Run in an Administrator PowerShell on the new machine. Installs a Windows service that starts after boot.',
      docker: 'Run on a Linux machine with Docker 23 or newer (BuildKit). The agent reads the host through read-only mounts.',
    })[tab.value],
)
const commandTitle = computed(
  () => ({ linux: 'Shell command', windows: 'PowerShell command', docker: 'Docker command' })[tab.value],
)
const status = computed(() => reportStatus(Object.values(store.machines), onlineAtOpen, openedAt, name.value))
const waitingFor = computed(() => name.value.trim() || 'the new machine')

function flash(label: string, ok: boolean) {
  copyLabel.value = label
  copied.value = ok
  setTimeout(() => {
    copyLabel.value = 'Copy'
    copied.value = false
  }, 2000)
}

async function copy() {
  try {
    await navigator.clipboard.writeText(command.value)
    flash('Copied', true)
    return
  } catch {
  }
  const el = document.getElementById('kite-install-cmd')
  if (!el) return
  window.getSelection()?.selectAllChildren(el)
  const ok = document.execCommand('copy')
  flash(ok ? 'Copied' : 'Press Ctrl+C', ok)
}

let downOnBackdrop = false
const onDown = (e: MouseEvent) => (downOnBackdrop = e.target === e.currentTarget)
const onUp = (e: MouseEvent) => {
  if (downOnBackdrop && e.target === e.currentTarget) emit('close')
  downOnBackdrop = false
}

const tabs: { id: Tab; label: string; icon: 'terminal' | 'server' | 'box' }[] = [
  { id: 'linux', label: 'Linux', icon: 'terminal' },
  { id: 'windows', label: 'Windows', icon: 'server' },
  { id: 'docker', label: 'Docker', icon: 'box' },
]
</script>

<template>
  <div class="backdrop" @mousedown="onDown" @mouseup="onUp">
    <div class="modal" role="dialog" aria-modal="true" aria-label="Add a machine">
      <header class="head">
        <div>
          <h2>Add a machine</h2>
          <p class="muted sub">Install the lightweight agent and it will appear automatically</p>
        </div>
        <button class="btn-ghost btn-icon" title="Close" aria-label="Close" @click="emit('close')">
          <Icon name="close" :size="16" />
        </button>
      </header>

      <p v-if="error" class="banner crit" role="alert">
        <Icon name="alert" :size="14" />
        <span>{{ error }}</span>
      </p>
      <p v-else-if="info && noDownloadsMessage(info)" class="banner warn">
        <Icon name="alert" :size="14" />
        <span>{{ noDownloadsMessage(info) }}</span>
      </p>

      <template v-if="info && !noDownloadsMessage(info)">
        <nav class="seg" role="tablist" aria-label="Target platform">
          <button
            v-for="t in tabs"
            :key="t.id"
            role="tab"
            :aria-selected="tab === t.id"
            :class="{ act: tab === t.id }"
            @click="tab = t.id"
          >
            <Icon :name="t.icon" :size="14" />
            <span>{{ t.label }}</span>
          </button>
        </nav>

        <div class="fields">
          <label class="field">
            <span class="lbl">Name <span class="faint">(optional)</span></span>
            <input v-model="name" type="text" placeholder="Defaults to hostname" spellcheck="false" />
          </label>
          <label class="field">
            <span class="lbl">Hub address</span>
            <input v-model="hub" type="text" spellcheck="false" />
          </label>
        </div>

        <p v-if="nameError" class="banner warn">
          <Icon name="alert" :size="14" />
          <span>{{ nameError }}</span>
        </p>
        <p v-if="warning" class="banner warn">
          <Icon name="alert" :size="14" />
          <span>{{ warning }}</span>
        </p>

        <template v-if="command">
          <div class="cmd-wrap">
            <div class="cmd-bar">
              <span class="muted">{{ commandTitle }}</span>
              <button class="btn-primary copy-btn" @click="copy">
                <Icon :name="copied ? 'check' : 'copy'" :size="13" />
                <span>{{ copyLabel }}</span>
              </button>
            </div>
            <pre id="kite-install-cmd" class="cmd mono">{{ command }}</pre>
          </div>
          <p class="muted hint">{{ hint }}</p>
        </template>

        <div v-if="status.state === 'online'" class="status ok">
          <span class="status-left">
            <Icon name="check" :size="15" />
            <span><strong>{{ status.name }}</strong> is online</span>
          </span>
          <a :href="machinePath(status.name)" class="open-link" @click="emit('close')">
            <span>Open machine</span>
            <Icon name="chevron-right" :size="14" />
          </a>
        </div>
        <p v-else-if="status.state === 'already'" class="muted already">
          {{ status.name }} is already reporting. Running the command again upgrades its agent.
        </p>
        <div v-else-if="command" class="status waiting">
          <i class="wait-dot"></i>
          <span>Waiting for {{ waitingFor }} to report…</span>
        </div>
      </template>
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
  padding: 7vh 16px 24px;
  overflow-y: auto;
  z-index: 40;
  animation: kite-fade-in 120ms ease-out;
}

.modal {
  width: min(680px, 100%);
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
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

h2 {
  font-size: 16px;
  font-weight: 600;
  margin: 0;
}

.sub {
  font-size: 13px;
  margin: 2px 0 0;
}

.seg {
  display: inline-flex;
  align-self: flex-start;
  padding: 3px;
  gap: 2px;
  background: var(--bg);
  border: 1px solid var(--line);
  border-radius: 8px;
}

.seg button {
  height: 28px;
  padding: 0 12px;
  border: 0;
  background: transparent;
  color: var(--muted);
  border-radius: 5px;
}

.seg button:hover:not(:disabled) {
  color: var(--text);
  background: transparent;
}

.seg button.act {
  background: var(--raised);
  color: var(--text);
}

.fields {
  display: grid;
  grid-template-columns: 1fr 1.5fr;
  gap: 12px;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.lbl {
  font-size: 12px;
  font-weight: 500;
  color: var(--muted);
}

input {
  width: 100%;
  font-size: 13px;
}

.cmd-wrap {
  border: 1px solid var(--line-strong);
  border-radius: 8px;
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
  padding: 0 10px;
  font-size: 12px;
}

.cmd {
  padding: 12px;
  font-size: 12px;
  line-height: 1.55;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  margin: 0;
  max-height: 180px;
  overflow-y: auto;
}

.hint,
.already {
  margin: 0;
  font-size: 12px;
  line-height: 1.45;
}

.banner {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin: 0;
  padding: 9px 11px;
  font-size: 13px;
  border-radius: var(--r-sm);
}

.banner.warn {
  color: var(--warn);
  background: var(--warn-soft);
}

.banner.crit {
  color: var(--crit);
  background: var(--crit-soft);
}

.status {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 10px 12px;
  border-radius: var(--r-sm);
  font-size: 13px;
}

.status.ok {
  color: var(--ok);
  background: var(--ok-soft);
}

.status-left {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.open-link {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-weight: 600;
  text-decoration: none;
  color: var(--ok);
}

.open-link:hover {
  text-decoration: underline;
}

.status.waiting {
  justify-content: flex-start;
  color: var(--muted);
  background: var(--bg);
  border: 1px solid var(--line);
}

.wait-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--warn);
  animation: kite-pulse 1.4s ease-in-out infinite;
}

@media (max-width: 600px) {
  .fields {
    grid-template-columns: 1fr;
  }
  .seg {
    width: 100%;
  }
  .seg button {
    flex: 1;
  }
}
</style>
