import { describe, expect, it } from 'vitest'

import { ApiError } from '@/api/errors'
import type { Me } from '@/api/types'

import { decideAuth, type AuthDecisionInput } from './authDecision'

function me(overrides: Partial<Me> = {}, user: Partial<Me['user']> = {}): Me {
  return {
    user: {
      id: 'u1',
      email: 'ops@example.test',
      username: 'ops',
      display_name: 'Ops',
      role: { id: 'r1', name: 'admin' },
      is_active: true,
      totp_enabled: false,
      locale: 'en',
      must_change_password: false,
      last_login_at: null,
      created_at: '2026-01-01T00:00:00Z',
      updated_at: '2026-01-01T00:00:00Z',
      ...user,
    },
    permissions: ['*'],
    csrf_token: 'csrf',
    session_expires_at: null,
    auth_method: 'session',
    must_setup_2fa: false,
    ...overrides,
  }
}

const base: AuthDecisionInput = {
  pathname: '/servers',
  search: '?status=down',
  me: { status: 'pending' },
  setup: { status: 'pending' },
}

describe('decideAuth', () => {
  it('waits for Me', () => {
    expect(decideAuth(base)).toEqual({ kind: 'loading' })
  })

  it('allows a signed-in user', () => {
    expect(decideAuth({ ...base, me: { status: 'success', data: me() } })).toEqual({
      kind: 'allow',
      mustChangePassword: false,
    })
  })

  it('flags a forced password change for session users only', () => {
    const forced = me({}, { must_change_password: true })
    expect(decideAuth({ ...base, me: { status: 'success', data: forced } })).toMatchObject({
      mustChangePassword: true,
    })
    const token = me({ auth_method: 'api_token' }, { must_change_password: true })
    expect(decideAuth({ ...base, me: { status: 'success', data: token } })).toMatchObject({
      mustChangePassword: false,
    })
  })

  it('keeps users who must enrol 2FA on /profile', () => {
    const data = me({ must_setup_2fa: true })
    expect(decideAuth({ ...base, me: { status: 'success', data } })).toEqual({
      kind: 'redirect',
      to: '/profile',
    })
    expect(
      decideAuth({ ...base, pathname: '/profile', search: '', me: { status: 'success', data } }),
    ).toMatchObject({
      kind: 'allow',
    })
  })

  it('sends MFA-pending sessions to /login/2fa with next', () => {
    const error = new ApiError(401, 'mfa_required', 'MFA required')
    expect(decideAuth({ ...base, me: { status: 'error', error } })).toEqual({
      kind: 'redirect',
      to: '/login/2fa?next=%2Fservers%3Fstatus%3Ddown',
    })
  })

  it('checks setup status after a 401', () => {
    const error = new ApiError(401, 'unauthorized', 'Unauthorized')
    expect(decideAuth({ ...base, me: { status: 'error', error } })).toEqual({ kind: 'loading' })
    expect(
      decideAuth({
        ...base,
        me: { status: 'error', error },
        setup: { status: 'success', needsSetup: true },
      }),
    ).toEqual({ kind: 'redirect', to: '/setup' })
    expect(
      decideAuth({
        ...base,
        me: { status: 'error', error },
        setup: { status: 'success', needsSetup: false },
      }),
    ).toEqual({ kind: 'redirect', to: '/login?next=%2Fservers%3Fstatus%3Ddown' })
    expect(
      decideAuth({
        ...base,
        pathname: '/',
        search: '',
        me: { status: 'error', error },
        setup: { status: 'error' },
      }),
    ).toEqual({
      kind: 'redirect',
      to: '/login',
    })
  })

  it('reports connection errors', () => {
    const error = new ApiError(0, 'network_error', 'offline')
    expect(decideAuth({ ...base, me: { status: 'error', error } })).toEqual({
      kind: 'error',
      error,
    })
  })
})
