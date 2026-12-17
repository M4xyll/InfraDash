/**
 * Shared primitives of the InfraDash REST API v1 (docs/api.md, preamble and
 * architecture.md §3). Every type in src/api/types mirrors the contract
 * exactly: snake_case fields, nullable response fields typed `T | null`.
 */

/** UUID v4 string. */
export type Uuid = string
/** RFC 3339 UTC timestamp string. */
export type Timestamp = string
/** IPv4 or IPv6 address string. */
export type IP = string
/** CIDR string (e.g. "10.0.0.0/24"). */
export type CIDR = string

/** Supported UI / user locales. */
export type Locale = 'en' | 'fr'

/** Paginated list envelope (`List<T>`). */
export interface List<T> {
  items: T[]
  total: number
  limit: number
  offset: number
}

/** Unpaginated list envelope (`{ items: T[] }`). */
export interface Items<T> {
  items: T[]
}

/** Standard pagination/search query parameters. */
export interface ListParams {
  /** Default 50, max 500. */
  limit?: number
  offset?: number
  q?: string
  sort?: string
}

/** Error codes returned in `{ error: { code } }`. */
export type ErrorCode =
  | 'bad_request'
  | 'validation_failed'
  | 'unauthorized'
  | 'mfa_required'
  | 'forbidden'
  | 'not_found'
  | 'conflict'
  | 'rate_limited'
  | 'payload_too_large'
  | 'setup_required'
  | 'setup_completed'
  | 'invalid_token'
  | 'unsupported_protocol'
  | 'module_disabled'
  | 'internal'

/** Error response body. `details` maps field names to messages (422). */
export interface ApiErrorBody {
  error: {
    code: ErrorCode
    message: string
    details?: Record<string, string>
  }
}

export type AssetKind = 'server' | 'vm' | 'container'
export type AssetStatus = 'up' | 'down' | 'degraded' | 'unknown' | 'maintenance' | 'monitoring_off'
export type Source = 'manual' | 'agent' | 'proxmox'
export type TimeRange = '1h' | '6h' | '24h' | '7d' | '30d'

/** Compact `{ id, name }` reference (locations, pools, targets, subnets...). */
export interface NamedRef {
  id: Uuid
  name: string
}

/** Compact reference to an asset. */
export interface AssetRef {
  id: Uuid
  kind: AssetKind
  name: string
  status: AssetStatus
}

/** `{ ok, message }` result of test/sync endpoints. */
export interface OkMessage {
  ok: boolean
  message: string
  details?: Record<string, unknown>
}

/** `GET /healthz`, `GET /readyz`. */
export interface HealthStatus {
  status: 'ok' | 'unavailable'
}
