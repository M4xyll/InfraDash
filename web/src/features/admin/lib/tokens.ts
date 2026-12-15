import type { ApiToken } from '@/api/types'
import { toDate } from '@/lib/format'

/** Lifecycle state of an API token (labels: common:status.token.*). */
export type TokenState = 'active' | 'expired' | 'revoked'

/** State of a token at `now` (ms). Revocation wins over expiry. */
export function tokenState(
  token: Pick<ApiToken, 'revoked_at' | 'expires_at'>,
  now: number,
): TokenState {
  if (token.revoked_at) return 'revoked'
  const expires = toDate(token.expires_at)
  if (expires && expires.getTime() <= now) return 'expired'
  return 'active'
}

/** Expiry choices of the create dialog. */
export const EXPIRY_PRESETS = ['7', '30', '90', '365', 'never', 'custom'] as const
export type ExpiryPreset = (typeof EXPIRY_PRESETS)[number]

/** Server bounds of `expires_in_days`. */
export const EXPIRY_LIMITS = { min: 1, max: 3650 } as const

/** `expires_in_days` for a preset (null = never expires). */
export function expiresInDays(preset: ExpiryPreset, customDays: number | null): number | null {
  if (preset === 'never') return null
  if (preset === 'custom') return customDays
  return Number(preset)
}

/** Expiry date a preset would produce, for the live preview (null = never). */
export function expiryDate(days: number | null, now: number): Date | null {
  if (days === null || !Number.isFinite(days)) return null
  return new Date(now + days * 86_400_000)
}

/**
 * Full TV address from the server's `kiosk_url` ("/tv#token=…"). The token
 * stays in the fragment, which browsers never send to servers.
 */
export function kioskAddress(origin: string, kioskUrl: string): string {
  const base = origin.replace(/\/+$/, '')
  const path = kioskUrl.startsWith('/') ? kioskUrl : `/${kioskUrl}`
  return `${base}${path}`
}

/** Sort order of the tokens table: active first, then newest. */
export function compareTokens(a: ApiToken, b: ApiToken, now: number): number {
  const rank = { active: 0, expired: 1, revoked: 2 } as const
  const diff = rank[tokenState(a, now)] - rank[tokenState(b, now)]
  if (diff !== 0) return diff
  return b.created_at.localeCompare(a.created_at)
}
