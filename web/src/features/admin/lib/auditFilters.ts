import type { AuditActorType, AuditListParams } from '@/api/types'

/** Actor types accepted by `GET /audit?actor_type`. */
export const AUDIT_ACTOR_TYPES: readonly AuditActorType[] = [
  'user',
  'api_token',
  'agent',
  'system',
  'anonymous',
]

/** Target types written by the server today (the filter also accepts others from the URL). */
export const AUDIT_TARGET_TYPES = [
  'user',
  'role',
  'api_token',
  'session',
  'settings',
  'asset',
  'agent',
] as const

/** Date range presets of the audit filter. */
export const AUDIT_RANGES = ['24h', '7d', '30d', 'custom'] as const
export type AuditRange = (typeof AUDIT_RANGES)[number]

const RANGE_MS: Record<Exclude<AuditRange, 'custom'>, number> = {
  '24h': 86_400_000,
  '7d': 7 * 86_400_000,
  '30d': 30 * 86_400_000,
}

/** URL-backed filter values (strings as read from the query string). */
export interface AuditFilterValues {
  actor_type?: string
  actor_id?: string
  action?: string
  target_type?: string
  target_id?: string
  success?: string
  range?: string
  from?: string
  to?: string
}

/** Names of the URL parameters holding audit filters. */
export const AUDIT_FILTER_KEYS = [
  'actor_type',
  'actor_id',
  'action',
  'target_type',
  'target_id',
  'success',
  'range',
  'from',
  'to',
] as const satisfies readonly (keyof AuditFilterValues)[]

function isActorType(value: string | undefined): value is AuditActorType {
  return (AUDIT_ACTOR_TYPES as readonly string[]).includes(value ?? '')
}

function isRange(value: string | undefined): value is AuditRange {
  return (AUDIT_RANGES as readonly string[]).includes(value ?? '')
}

function validIso(value: string | undefined): string | undefined {
  if (!value) return undefined
  const ms = Date.parse(value)
  return Number.isNaN(ms) ? undefined : new Date(ms).toISOString()
}

/**
 * Turns URL filters into `GET /audit` parameters. Presets are relative to
 * `now`, which callers round (to the minute) so the query key stays stable.
 * Invalid values are dropped rather than sent (the server would answer 400).
 */
export function buildAuditParams(
  filters: AuditFilterValues,
  page: { limit: number; offset: number },
  now: number,
): AuditListParams {
  const params: AuditListParams = { limit: page.limit, offset: page.offset }
  if (isActorType(filters.actor_type)) params.actor_type = filters.actor_type
  const text = (v: string | undefined) => v?.trim().slice(0, 200) || undefined
  params.actor_id = text(filters.actor_id)
  params.action = text(filters.action)
  params.target_type = text(filters.target_type)
  params.target_id = text(filters.target_id)
  if (filters.success === 'true') params.success = true
  if (filters.success === 'false') params.success = false
  const range = isRange(filters.range) ? filters.range : undefined
  if (range === 'custom') {
    params.from = validIso(filters.from)
    params.to = validIso(filters.to)
  } else if (range) {
    params.from = new Date(now - RANGE_MS[range]).toISOString()
  }
  // Drop undefined keys so equal filters give equal query keys.
  return Object.fromEntries(Object.entries(params).filter(([, v]) => v !== undefined))
}

/** True when a custom range ends before it starts (the server rejects it). */
export function isInvertedRange(from: string | undefined, to: string | undefined): boolean {
  const a = from ? Date.parse(from) : Number.NaN
  const b = to ? Date.parse(to) : Number.NaN
  return !Number.isNaN(a) && !Number.isNaN(b) && b < a
}

/** ISO timestamp → value of an `<input type="datetime-local">` (local time). */
export function toLocalInput(iso: string | undefined): string {
  if (!iso) return ''
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return ''
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

/** `<input type="datetime-local">` value → ISO timestamp (null when empty/invalid). */
export function fromLocalInput(value: string): string | null {
  if (!value) return null
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? null : date.toISOString()
}

/** i18n-safe id of an action ("user.reset_password" → "user_reset_password"). */
export function auditActionId(action: string): string {
  return action.replace(/[^a-z0-9_]/gi, '_')
}
