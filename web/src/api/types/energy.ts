/** docs/api.md §11 "Energy & costs". */
import type { AssetRef, Timestamp, TimeRange, Uuid } from './common'

export type EnergySourceType = 'redfish' | 'ipmi' | 'pdu' | 'manual'
export type EnergySourceStatus = 'pending' | 'ok' | 'error' | 'disabled'

/** A `{ id, name }` reference (location, PDU). */
export interface EnergyNamedRef {
  id: Uuid
  name: string
}

export interface RedfishConfig {
  /** https://host[:port] */
  url: string
  username: string
  /** default true */
  verify_tls: boolean
  /** "" or AA:BB:… */
  tls_fingerprint_sha256: string
  /** "" = first chassis reporting power */
  chassis_id: string
}

export type IpmiPrivilege = 'user' | 'operator' | 'administrator'

export interface IpmiConfig {
  host: string
  /** default 623 */
  port: number
  /** ≤ 16 bytes */
  username: string
  /** 0 = automatic (17, else 3) */
  cipher_suite: 0 | 3 | 17
  /** default user */
  privilege: IpmiPrivilege
}

export interface ManualConfig {
  /** constant draw, 0 < watts ≤ 100000 */
  watts: number
}

/** `pdu` sources have an empty config: their outlets are listed in `outlets`. */
export type EnergySourceConfig = RedfishConfig | IpmiConfig | ManualConfig | Record<string, never>

export interface EnergySourceOutlet {
  pdu: EnergyNamedRef
  outlet: number
}

/** `GET /energy/servers/{id}`. */
export interface EnergySource {
  asset: AssetRef
  type: EnergySourceType
  enabled: boolean
  poll_interval_seconds: number
  config: EnergySourceConfig
  /** 'password' for redfish/ipmi */
  secret_fields_set: string[]
  /** pdu sources only, else [] */
  outlets: EnergySourceOutlet[]
  status: EnergySourceStatus
  last_error: string
  last_reading_at: Timestamp | null
  last_watts: number | null
  created_at: Timestamp
  updated_at: Timestamp
}

/** `PUT /energy/servers/{id}` (full replace). */
export interface EnergySourceInput {
  type: EnergySourceType
  /** default true */
  enabled?: boolean
  /** 10..3600, default 60 */
  poll_interval_seconds?: number
  config?: Partial<RedfishConfig> | Partial<IpmiConfig> | Partial<ManualConfig>
  /** Merged while the type is unchanged ("" clears, missing kept). */
  secrets?: Record<string, string>
  /** pdu sources only (1–8). */
  outlets?: { pdu_id: Uuid; outlet: number }[]
}

export type PduProfile = 'apc' | 'raritan' | 'eaton' | 'custom'
export type SnmpVersion = 'v2c' | 'v3'
export type SnmpAuthProtocol = '' | 'sha' | 'sha256'
export type SnmpPrivProtocol = '' | 'aes'

export interface EnergyPDU {
  id: Uuid
  name: string
  location: EnergyNamedRef | null
  host: string
  port: number
  snmp_version: SnmpVersion
  v3_username: string
  v3_auth_protocol: SnmpAuthProtocol
  v3_priv_protocol: SnmpPrivProtocol
  profile: PduProfile
  /** custom profile only, else "" */
  oid_template: string
  multiplier: number
  /** community | auth_password, priv_password */
  secret_fields_set: string[]
  /** mapped outlets, by outlet number */
  outlets: { outlet: number; asset: AssetRef }[]
  notes: string
  created_at: Timestamp
  updated_at: Timestamp
}

/** `POST /energy/pdus` (and `PATCH`, every field optional). */
export interface EnergyPDUInput {
  name?: string
  location_id?: Uuid | null
  host?: string
  /** default 161 */
  port?: number
  snmp_version?: SnmpVersion
  v3_username?: string
  v3_auth_protocol?: SnmpAuthProtocol
  v3_priv_protocol?: SnmpPrivProtocol
  profile?: PduProfile
  oid_template?: string
  /** default 1 */
  multiplier?: number
  notes?: string
  secrets?: Record<string, string>
}

export interface EnergyTariff {
  id: Uuid
  /** null = default tariff (servers without a location tariff) */
  location: EnergyNamedRef | null
  /** ISO 4217, e.g. EUR */
  currency: string
  price_per_kwh: number
  /** YYYY-MM-DD, UTC */
  effective_from: string
  /** next tariff's start (exclusive) */
  effective_to: string | null
  current: boolean
  notes: string
  created_at: Timestamp
  updated_at: Timestamp
}

/** `POST /energy/tariffs`; `PATCH` takes the same fields but `location_id`. */
export interface EnergyTariffInput {
  location_id?: Uuid | null
  currency?: string
  /** 0..1000, ≤ 6 decimals */
  price_per_kwh?: number
  /** YYYY-MM-DD ≥ 2000-01-01 */
  effective_from?: string
  notes?: string
}

/** `GET /energy/tariffs` filter. */
export interface EnergyTariffListParams {
  /** A location id, or 'none' for the default tariffs only. */
  location_id?: string
}

export interface EnergyTestResult {
  ok: boolean
  message: string
  watts: number | null
}

export interface Money {
  currency: string
  amount: number
}

export interface EnergyServerSource {
  type: EnergySourceType
  enabled: boolean
  status: EnergySourceStatus
  last_error: string
  last_reading_at: Timestamp | null
  poll_interval_seconds: number
}

export interface EnergyServerTariff {
  id: Uuid
  currency: string
  price_per_kwh: number
  location: EnergyNamedRef | null
}

export interface EnergyServer {
  asset: AssetRef
  location: EnergyNamedRef | null
  /** null: no source (past consumption only) */
  source: EnergyServerSource | null
  /** live draw (last reading, if recent) */
  watts: number | null
  avg_watts_24h: number | null
  month_to_date_kwh: number
  forecast_kwh: number
  last_month_kwh: number
  /** share of the tracked part of the month that has readings */
  coverage_pct: number | null
  /** in effect today */
  tariff: EnergyServerTariff | null
  cost_per_hour: Money | null
  month_to_date_cost: Money[]
  forecast_cost: Money[]
  last_month_cost: Money[]
}

export interface EnergyCurrencyTotals {
  currency: string
  cost_per_hour: number
  month_to_date: number
  forecast: number
  last_month: number
}

/** `GET /energy/summary`. */
export interface EnergySummary {
  generated_at: Timestamp
  /** UTC month; `end` is exclusive */
  month: { start: Timestamp; end: Timestamp; elapsed_pct: number }
  live: { watts: number; servers_reporting: number; servers_configured: number; errors: number }
  energy: {
    month_to_date_kwh: number
    forecast_kwh: number
    last_month_kwh: number
    /** consumed while no tariff applied */
    uncosted_month_to_date_kwh: number
  }
  costs: EnergyCurrencyTotals[]
  /** highest live draw first, then servers without live reading, by name */
  servers: EnergyServer[]
}

/** `GET /energy/servers/{id}/history`. */
export interface EnergyHistory {
  asset_id: Uuid
  range: TimeRange
  step_seconds: number
  points: { ts: Timestamp; watts: number }[]
}

export interface EnergyDay {
  /** YYYY-MM-DD */
  day: string
  kwh: number
  costs: Money[]
}

/** `GET /energy/daily`. */
export interface EnergyDaily {
  /** YYYY-MM */
  month: string
  asset_id: Uuid | null
  days: EnergyDay[]
  total_kwh: number
  costs: Money[]
}

export interface EnergyDailyParams {
  /** YYYY-MM, default: current UTC month */
  month?: string
  asset_id?: Uuid
}

/** `energy.reading` realtime payload (topic `energy`). */
export interface EnergyReading {
  asset_id: Uuid
  ts: Timestamp
  watts: number
}
