import { beforeEach, describe, expect, it } from 'vitest'
import { applySample, applyStatus, clearAuth, isStale, shouldRetryConnect, store } from './store'
import { api, HttpError } from './api'
import { parseHash } from './router'

const sample = { v: 1, machine: 'new', os: 'linux', hostname: 'h', time: '', interval_sec: 5 }

describe('store', () => {
  beforeEach(() => {
    for (const k of Object.keys(store.machines)) delete store.machines[k]
  })

  it('applySample adds an unknown machine', () => {
    applySample({ machine: 'new', online: true, ts: 1234, sample })
    expect(store.machines.new.online).toBe(true)
    expect(store.machines.new.last_seen).toBe(1234)
    expect(store.machines.new.latest.machine).toBe('new')
    expect(store.lastUpdate).toBe(1234)
  })

  it('applyStatus marks machines offline', () => {
    applySample({ machine: 'new', online: true, ts: 1, sample })
    applyStatus([{ name: 'new', online: false }, { name: 'ghost', online: true }])
    expect(store.machines.new.online).toBe(false)
    expect(store.machines.ghost).toBeUndefined()
  })
})

describe('router', () => {
  it('parseHash', () => {
    expect(parseHash('')).toEqual({ name: 'overview' })
    expect(parseHash('#/')).toEqual({ name: 'overview' })
    expect(parseHash('#/m/my%20pc')).toEqual({ name: 'machine', machine: 'my pc', range: 'live' })
    expect(parseHash('#/m/pc?r=7d')).toEqual({ name: 'machine', machine: 'pc', range: '7d' })
    expect(parseHash('#/m/pc?r=bogus')).toEqual({ name: 'machine', machine: 'pc', range: 'live' })
    expect(parseHash('#/login?next=%23%2Fm%2Fx')).toEqual({ name: 'login', next: '#/m/x' })
  })
})

describe('stream watchdog', () => {
  it('isStale after 20 s without any message', () => {
    expect(isStale(1_000, 20_999)).toBe(false)
    expect(isStale(1_000, 21_001)).toBe(true)
    expect(isStale(0, 50_000)).toBe(false) // nothing received yet: not stale, still connecting
  })
})

describe('connect retry', () => {
  it('retries everything except a 401', () => {
    expect(shouldRetryConnect(new HttpError(401, 'login required'))).toBe(false)
    expect(shouldRetryConnect(new HttpError(502, 'bad gateway'))).toBe(true)
    expect(shouldRetryConnect(new TypeError('Failed to fetch'))).toBe(true)
  })
})

describe('signed out', () => {
  const signedIn = () => {
    store.machines['pc'] = { name: 'pc', os: 'linux', online: true, last_seen: 1, interval_sec: 5, latest: { ...sample, machine: 'pc' } }
    store.connected = true
    store.lastUpdate = 5
    store.session = { accounts_exist: true, logged_in: true, user: { name: 'a', role: 'admin' } }
  }

  it('clearAuth drops everything a signed-in tab held', () => {
    signedIn()
    clearAuth()
    expect(Object.keys(store.machines)).toEqual([])
    expect(store.connected).toBe(false)
    expect(store.lastUpdate).toBe(0)
    expect(store.session).toEqual({ accounts_exist: true, logged_in: false, user: null })
  })

  it('a "login required" answer from the hub clears the tab', async () => {
    signedIn()
    const g = globalThis as any
    const saved = { window: g.window, fetch: g.fetch }
    g.window = { location: { hash: '#/m/pc' } }
    g.fetch = async () => new Response('login required', { status: 401 })
    try {
      await expect(api.getMachines()).rejects.toThrow()
    } finally {
      g.window = saved.window
      g.fetch = saved.fetch
    }
    expect(Object.keys(store.machines)).toEqual([])
    expect(store.session?.logged_in).toBe(false)
  })
})
