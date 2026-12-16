/** docs/api.md §7: monitors, status and notifications. */
import type { Asset } from './inventory'
import type { AssetRef, AssetStatus, NamedRef, TimeRange, Timestamp, Uuid } from './common'

export type MonitorType = 'icmp' | 'tcp' | 'http'
export type MonitorStatus = 'up' | 'down' | 'unknown' | 'paused'
export type HttpMethod = 'GET' | 'HEAD' | 'POST'

export interface Monitor {
  id: Uuid
  asset: AssetRef | null
  name: string
  type: MonitorType
  target: string
  port: number | null
  interval_seconds: number
  timeout_ms: number
  failure_threshold: number
  http_method: HttpMethod
  expected_status: string
  http_keyword: string
  verify_tls: boolean
  enabled: boolean
  status: MonitorStatus
  consecutive_failures: number
  last_checked_at: Timestamp | null
  last_latency_ms: number | null
  last_error: string
  status_changed_at: Timestamp | null
  /** Percent, null without data. */
  uptime_24h: number | null
  /** Percent, null without data. */
  uptime_7d: number | null
  created_at: Timestamp
  updated_at: Timestamp
}

export interface MonitorResult {
  ts: Timestamp
  ok: boolean
  latency_ms: number | null
  error: string
}

/** `GET /monitors/{id}/results` (≤ 720 points, downsampled). */
export interface MonitorResults {
  points: MonitorResult[]
  uptime_pct: number | null
  avg_latency_ms: number | null
}

/** One calendar day (UTC) of GET /monitors/{id}/uptime. */
export interface MonitorUptimeDay {
  date: string
  checks: number
  down: number
  uptime_pct: number | null
}

export interface MonitorUptime {
  days: MonitorUptimeDay[]
  uptime_pct: number | null
}

/** A recurring weekly period during which an asset is expected down. */
export interface MaintenanceWindow {
  id: Uuid
  asset: AssetRef
  name: string
  /** 0 = Sunday .. 6 = Saturday (UTC). */
  weekdays: number[]
  /** Minutes from midnight UTC. */
  start_minute: number
  duration_minutes: number
  enabled: boolean
  created_at: Timestamp
  updated_at: Timestamp
}

export interface MaintenanceWindowRequest {
  asset_id?: Uuid
  name?: string
  weekdays?: number[]
  start_minute?: number
  duration_minutes?: number
  enabled?: boolean
}

export interface StatusEvent {
  id: number
  asset: AssetRef | null
  monitor: NamedRef | null
  from_status: string
  to_status: string
  reason: string
  occurred_at: Timestamp
}

export type StatusProblem = Asset & { duration_seconds: number }

export interface StatusSummary {
  assets: Record<AssetStatus, number> & { total: number }
  monitors: Record<MonitorStatus, number> & { total: number }
  agents: { total: number; online: number; offline: number }
  /** Assets down/degraded, longest first. */
  problems: StatusProblem[]
}

export type NotificationType = 'webhook' | 'discord' | 'slack' | 'telegram' | 'email'

export type NotificationEvent =
  | 'asset.down'
  | 'asset.up'
  | 'asset.degraded'
  | 'monitor.down'
  | 'monitor.up'
  | 'agent.offline'
  | 'agent.online'
  | 'ddos.started'
  | 'ddos.ended'
  | 'storage.threshold'
  | 'backup.failed'

export interface NotificationChannel {
  id: Uuid
  name: string
  type: NotificationType
  config: Record<string, unknown>
  /** Names of secret fields that have a value (values never returned). */
  secret_fields_set: string[]
  events: NotificationEvent[]
  enabled: boolean
  last_sent_at: Timestamp | null
  last_error: string
  created_at: Timestamp
  updated_at: Timestamp
}

/** `GET /monitors` query. */
export interface MonitorListParams {
  asset_id?: Uuid
  status?: MonitorStatus
  type?: MonitorType
  q?: string
  limit?: number
  offset?: number
}

/** `POST /monitors`. */
export interface CreateMonitorRequest {
  asset_id?: Uuid | null
  name: string
  type: MonitorType
  target: string
  port?: number | null
  interval_seconds?: number
  timeout_ms?: number
  failure_threshold?: number
  http_method?: HttpMethod
  expected_status?: string
  http_keyword?: string
  verify_tls?: boolean
  enabled?: boolean
}

/** `PATCH /monitors/{id}`. */
export type UpdateMonitorRequest = Partial<CreateMonitorRequest>

/** `GET /monitors/{id}/results` query. */
export interface MonitorResultsParams {
  range?: TimeRange
}

/** `GET /status/events` query. */
export interface StatusEventListParams {
  asset_id?: Uuid
  monitor_id?: Uuid
  from?: Timestamp
  to?: Timestamp
  limit?: number
  offset?: number
}

/** `POST /notifications/channels`. */
export interface CreateNotificationChannelRequest {
  name: string
  type: NotificationType
  config?: Record<string, unknown>
  secrets?: Record<string, string>
  events: NotificationEvent[]
  enabled?: boolean
}

/**
 * `PATCH /notifications/channels/{id}`. `secrets`: provided keys replaced,
 * missing keys kept, `""` clears.
 */
export type UpdateNotificationChannelRequest = Partial<CreateNotificationChannelRequest>
