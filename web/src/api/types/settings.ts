/** docs/api.md §2 "Settings". Keys are dotted, exactly as on the wire. */

export interface Settings {
  /** default "InfraDash" */
  'instance.name': string
  /** default "" (fallback: INFRADASH_PUBLIC_URL, then request host) */
  'instance.public_url': string
  /** default 0 = sum of servers' capacities */
  'bandwidth.total_capacity_mbps': number
  /** default 5000 (500..10000): cadence of the realtime pushes (ms) */
  'realtime.update_ms': number
  /** default 48 (6..720) */
  'metrics.raw_retention_hours': number
  /** default 90 (7..1095) */
  'metrics.rollup_retention_days': number
  /** default 30 (1..365) */
  'monitoring.results_retention_days': number
  /** default 365 (30..3650) */
  'audit.retention_days': number
  /** default 720 (5..10080) */
  'security.session_idle_minutes': number
  /** default 168 (1..2160) */
  'security.session_max_hours': number
  /** default false */
  'security.require_2fa': boolean
  /** default 85 (50..100) */
  'alerts.storage_warn_pct': number
  /** default 80 (10..100) */
  'alerts.bandwidth_warn_pct': number
  /** default 730 (30..3650): hourly energy rows */
  'energy.hourly_retention_days': number
  /** default true — optional modules (docs/api.md §2 "Optional modules") */
  'features.backups': boolean
  /** default true */
  'features.ddos': boolean
  /** default false */
  'features.energy': boolean
}

export type SettingKey = keyof Settings

/** `PATCH /settings` body. */
export type SettingsPatch = Partial<Settings>

/** `GET /settings/public` (any authenticated user). */
export interface PublicSettings {
  'instance.name': string
  'realtime.update_ms': number
  'alerts.storage_warn_pct': number
  'alerts.bandwidth_warn_pct': number
  'features.backups': boolean
  'features.ddos': boolean
  'features.energy': boolean
}
