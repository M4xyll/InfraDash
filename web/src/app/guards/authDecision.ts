import { hasCode, hasStatus } from '@/api/errors'
import type { Me } from '@/api/types'
import { loginPath } from '@/features/auth/lib/nextParam'

/** What the AuthGuard should render. */
export type AuthDecision =
  | { kind: 'loading' }
  | { kind: 'allow'; mustChangePassword: boolean }
  | { kind: 'redirect'; to: string }
  | { kind: 'error'; error: unknown }

export interface AuthDecisionInput {
  /** Current location (pathname + search), used for `?next=`. */
  pathname: string
  search: string
  me: { status: 'pending' | 'success' | 'error'; data?: Me | undefined; error?: unknown }
  /** GET /setup/status, only consulted after a 401. */
  setup: { status: 'pending' | 'success' | 'error'; needsSetup?: boolean | undefined }
}

/** Pages a user with `must_setup_2fa` may open (TOTP is enrolled on /profile). */
const TWO_FACTOR_SETUP_PATH = '/profile'

/**
 * Pure decision table of the AuthGuard:
 * - Me loaded → allow (forced to /profile while 2FA enrolment is required;
 *   blocking password change when `must_change_password`);
 * - 401 `mfa_required` → /login/2fa;
 * - 401 → /setup on a fresh instance, else /login?next=…;
 * - anything else (server unreachable, 5xx) → error screen with retry.
 */
export function decideAuth({ pathname, search, me, setup }: AuthDecisionInput): AuthDecision {
  if (me.data) {
    if (me.data.must_setup_2fa && pathname !== TWO_FACTOR_SETUP_PATH) {
      return { kind: 'redirect', to: TWO_FACTOR_SETUP_PATH }
    }
    return {
      kind: 'allow',
      mustChangePassword: me.data.user.must_change_password && me.data.auth_method === 'session',
    }
  }
  if (me.status === 'pending') return { kind: 'loading' }

  const next = `${pathname}${search}`
  if (hasCode(me.error, 'mfa_required'))
    return { kind: 'redirect', to: loginPath(next, '/login/2fa') }
  if (hasStatus(me.error, 401)) {
    if (setup.status === 'pending') return { kind: 'loading' }
    if (setup.status === 'success' && setup.needsSetup) return { kind: 'redirect', to: '/setup' }
    // Setup status unknown (error): the login page explains connection problems.
    return { kind: 'redirect', to: loginPath(next) }
  }
  return { kind: 'error', error: me.error }
}
