import { describe, expect, it } from 'vitest'
import { firstAdminCommand, isAdmin, loginError } from './session'
import type { SessionInfo } from './types'

const signedIn = (role: 'admin' | 'member'): SessionInfo => ({ accounts_exist: true, logged_in: true, user: { name: 'x', role } })

describe('session', () => {
  it('isAdmin', () => {
    expect(isAdmin(null)).toBe(false)
    expect(isAdmin({ accounts_exist: true, logged_in: false, user: null })).toBe(false)
    expect(isAdmin(signedIn('member'))).toBe(false)
    expect(isAdmin(signedIn('admin'))).toBe(true)
  })

  it('loginError explains each refusal', () => {
    expect(loginError(401)).toBe('Wrong username or password')
    expect(loginError(429)).toBe('Too many attempts; try again later')
    expect(loginError(403)).toBe('Sign in over HTTPS')
    expect(loginError(500)).toBe('Could not reach the hub')
  })

  it('firstAdminCommand', () => {
    expect(firstAdminCommand).toBe('docker compose exec hub /kite-hub user add <name> -admin')
  })
})
