/** docs/api.md §1: system, setup and authentication. */
import type { IP, Locale, Timestamp, Uuid } from './common'

/** `GET /setup/status` (public). */
export interface SetupStatus {
  needs_setup: boolean
  version: string
}

/** `POST /setup` (public, only while no user exists). */
export interface SetupRequest {
  setup_token: string
  email: string
  username: string
  display_name: string
  password: string
  instance_name: string
  locale: Locale
}

export interface RoleRef {
  id: Uuid
  name: string
}

export interface User {
  id: Uuid
  email: string
  username: string
  display_name: string
  role: RoleRef
  is_active: boolean
  totp_enabled: boolean
  locale: Locale
  must_change_password: boolean
  last_login_at: Timestamp | null
  created_at: Timestamp
  updated_at: Timestamp
}

export type AuthMethod = 'session' | 'api_token'

/** The authenticated caller (`GET /auth/me`). */
export interface Me {
  user: User
  /** Effective permissions; `['*']` for admins. */
  permissions: string[]
  /** Send as `X-CSRF-Token` on unsafe methods (session auth). */
  csrf_token: string
  /** null for bearer tokens. */
  session_expires_at: Timestamp | null
  auth_method: AuthMethod
  /** security.require_2fa is on and the user has no TOTP yet. */
  must_setup_2fa: boolean
}

export interface Session {
  id: Uuid
  ip: IP | null
  user_agent: string
  created_at: Timestamp
  last_seen_at: Timestamp
  expires_at: Timestamp
  current: boolean
}

/** `POST /auth/login`. `login` is an email or a username. */
export interface LoginRequest {
  login: string
  password: string
}

/** `POST /auth/login` response: MFA pending or fully authenticated. */
export type LoginResponse = { mfa_required: false; me: Me } | { mfa_required: true; me: null }

/** `POST /auth/2fa/verify`: TOTP code or recovery code. */
export interface TwoFactorVerifyRequest {
  code: string
}

/** `PATCH /auth/me`. */
export interface UpdateMeRequest {
  display_name?: string
  locale?: Locale
}

/** `POST /auth/password`. */
export interface ChangePasswordRequest {
  current_password: string
  new_password: string
}

/** `POST /auth/2fa/setup`. */
export interface TwoFactorSetupResponse {
  secret: string
  otpauth_url: string
}

/** `POST /auth/2fa/enable`. */
export interface TwoFactorEnableRequest {
  code: string
}

/** `POST /auth/2fa/enable` response: 10 codes, shown once. */
export interface TwoFactorEnableResponse {
  recovery_codes: string[]
}

/** `POST /auth/2fa/disable`. */
export interface TwoFactorDisableRequest {
  password: string
  code: string
}
