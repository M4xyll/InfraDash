/**
 * Module-level authentication state shared by the API client and the
 * realtime manager. Lives outside React so non-component code (fetch wrapper,
 * WebSocket manager) can read it synchronously.
 *
 * - session mode (default): cookie auth + X-CSRF-Token from the current Me.
 * - bearer mode (TV kiosk): `Authorization: Bearer idt_…`, no CSRF.
 */

export type AuthMode = { kind: 'session' } | { kind: 'bearer'; token: string }

type Listener = () => void

let csrfToken: string | null = null
let mode: AuthMode = { kind: 'session' }
let unauthorizedHandler: (() => void) | null = null
const modeListeners = new Set<Listener>()

/** Current CSRF token (from Me), or null when unknown. */
export function getCsrfToken(): string | null {
  return csrfToken
}

/** Called whenever a fresh Me is received. */
export function setCsrfToken(token: string | null): void {
  csrfToken = token
}

/** Current authentication mode. */
export function getAuthMode(): AuthMode {
  return mode
}

/** Switches to bearer mode (kiosk token) or back to session mode (null). */
export function setBearerToken(token: string | null): void {
  const next: AuthMode = token ? { kind: 'bearer', token } : { kind: 'session' }
  const changed =
    next.kind !== mode.kind ||
    (next.kind === 'bearer' && mode.kind === 'bearer' && next.token !== mode.token)
  mode = next
  if (changed) modeListeners.forEach((l) => l())
}

/** Subscribes to auth mode changes. Returns an unsubscribe function. */
export function subscribeAuthMode(listener: Listener): () => void {
  modeListeners.add(listener)
  return () => modeListeners.delete(listener)
}

/**
 * Registers the callback fired when a non-auth endpoint answers 401 (session
 * expired) or 403 `mfa_required`. The app uses it to invalidate the `me`
 * query, which lets the AuthGuard redirect.
 */
export function setUnauthorizedHandler(handler: (() => void) | null): void {
  unauthorizedHandler = handler
}

/** Fires the unauthorized handler (used by the client). */
export function notifyUnauthorized(): void {
  unauthorizedHandler?.()
}

/** Builds the auth headers for a request. */
export function authHeaders(unsafeMethod: boolean): Record<string, string> {
  if (mode.kind === 'bearer') return { Authorization: `Bearer ${mode.token}` }
  if (unsafeMethod && csrfToken) return { 'X-CSRF-Token': csrfToken }
  return {}
}
