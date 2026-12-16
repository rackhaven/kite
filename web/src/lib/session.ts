// Sign-in helpers kept free of Vue so they can be tested.
import type { SessionInfo } from './types'

/** Shown on a hub with no accounts yet, to create the first admin. */
export const firstAdminCommand = 'docker compose exec hub /kite-hub user add <name> -admin'

export function isAdmin(s: SessionInfo | null): boolean {
  return s?.user?.role === 'admin'
}

/** What to tell someone whose sign-in the hub refused, by HTTP status. */
export function loginError(status: number): string {
  switch (status) {
    case 401:
      return 'Wrong username or password'
    case 429:
      return 'Too many attempts; try again later'
    case 403:
      return 'Sign in over HTTPS'
    default:
      return 'Could not reach the hub'
  }
}
