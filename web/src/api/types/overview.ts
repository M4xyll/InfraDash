/** docs/api.md §9 "overview" (dashboard and TV). */
import type { DDoSEvent } from './ddos'
import type { StatusEvent } from './monitoring'
import type { AssetKind, AssetRef, AssetStatus, Timestamp, Uuid } from './common'

export interface OverviewProblem {
  id: Uuid
  kind: AssetKind
  name: string
  status: AssetStatus
  status_reason: string
  status_changed_at: Timestamp | null
  parent_name: string | null
  location_name: string | null
}

export interface Overview {
  generated_at: Timestamp
  instance_name: string
  assets: {
    total: number
    by_kind: Record<AssetKind, number>
    by_status: Record<AssetStatus, number>
  }
  problems: OverviewProblem[]
  agents: { total: number; online: number; offline: number }
  monitors: { total: number; up: number; down: number }
  bandwidth: {
    rx_bps: number
    tx_bps: number
    capacity_mbps: number
    usage_pct: number
    top: { asset: AssetRef; rx_bps: number; tx_bps: number }[]
  }
  ipam: {
    v4_size: string
    v4_used: number
    v4_free: string
    utilization_pct: number
    subnets: number
  }
  storage: { total_bytes: number; used_bytes: number; allocated_bytes: number; usage_pct: number }
  backup: {
    total_bytes: number
    used_bytes: number
    usage_pct: number
    targets: number
    failed_jobs: number
  }
  ddos: { active: number; last_24h: number; active_events: DDoSEvent[] }
  /** Last 10. */
  recent_events: StatusEvent[]
}
