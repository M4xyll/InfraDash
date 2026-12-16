/** docs/api.md §8 "anti-DDoS". */
import type { AssetRef, IP, NamedRef, Timestamp, Uuid } from './common'

export type DDoSEventStatus = 'active' | 'ended'

export interface DDoSEvent {
  id: Uuid
  integration: { id: Uuid; name: string; type: string }
  external_id: string
  ip: IP
  asset: AssetRef | null
  status: DDoSEventStatus
  vector: string
  peak_bps: number | null
  peak_pps: number | null
  started_at: Timestamp
  ended_at: Timestamp | null
  duration_seconds: number
  details: Record<string, unknown>
}

export type MitigationMode = 'auto' | 'permanent' | 'off' | 'unknown'

export interface ProtectedIP {
  integration: NamedRef
  ip: string
  asset: AssetRef | null
  mitigation: MitigationMode
  under_attack: boolean
  updated_at: Timestamp
}

export interface DDoSSummary {
  active_attacks: number
  attacks_24h: number
  attacks_30d: number
  protected_ips: number
  ips_under_attack: number
  max_peak_bps_30d: number | null
  last_attack: DDoSEvent | null
  providers: {
    id: Uuid
    name: string
    type: string
    status: string
    last_sync_at: Timestamp | null
    /** Seconds between two syncs: the fastest the provider data can change. */
    sync_interval_seconds: number
  }[]
  /** Last 30 days; `day` is YYYY-MM-DD. */
  timeline: { day: string; attacks: number; peak_bps: number | null }[]
}

/** `GET /ddos/events` query. */
export interface DDoSEventListParams {
  status?: DDoSEventStatus
  ip?: string
  asset_id?: Uuid
  integration_id?: Uuid
  from?: Timestamp
  to?: Timestamp
  limit?: number
  offset?: number
}

/** `GET /ddos/ips` query. */
export interface ProtectedIPListParams {
  integration_id?: Uuid
  under_attack?: boolean
  limit?: number
  offset?: number
}

/** Body of the public inbound hook `POST /api/hooks/ddos/{integration_id}`. */
export interface DDoSWebhookPayload {
  events: {
    id: string
    ip: string
    status: DDoSEventStatus
    vector?: string
    peak_bps?: number
    peak_pps?: number
    started_at?: Timestamp
    ended_at?: Timestamp
  }[]
}
