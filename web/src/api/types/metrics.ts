/** docs/api.md §6 "Metrics & bandwidth". Rates are bits per second. */
import type { AssetRef, TimeRange, Timestamp, Uuid } from './common'

export interface MetricPoint {
  ts: Timestamp
  cpu_pct: number | null
  mem_used: number | null
  mem_total: number | null
  disk_used: number | null
  disk_total: number | null
  net_rx_bps: number | null
  net_tx_bps: number | null
  load1: number | null
}

export interface MetricSeries {
  asset_id: Uuid
  range: TimeRange
  step_seconds: number
  points: MetricPoint[]
}

export interface BandwidthAsset {
  asset: AssetRef
  parent_id: Uuid | null
  location_id: Uuid | null
  rx_bps: number
  tx_bps: number
  capacity_mbps: number | null
  usage_pct: number | null
}

export interface BandwidthSummary {
  ts: Timestamp
  total: { rx_bps: number; tx_bps: number; capacity_mbps: number; usage_pct: number }
  /** Servers and VMs with live data, sorted by rx+tx desc. */
  assets: BandwidthAsset[]
}

export interface BandwidthPoint {
  ts: Timestamp
  rx_bps: number
  tx_bps: number
}

export interface BandwidthStats {
  rx_avg: number
  tx_avg: number
  rx_max: number
  tx_max: number
  rx_p95: number
  tx_p95: number
  rx_bytes: number
  tx_bytes: number
}

export interface BandwidthHistory {
  /** null = total of servers. */
  asset_id: Uuid | null
  range: TimeRange
  step_seconds: number
  points: BandwidthPoint[]
  stats: BandwidthStats
}

/** `GET /metrics/assets/{id}` query. */
export interface MetricSeriesParams {
  range?: TimeRange
}

/** `GET /bandwidth/history` query. */
export interface BandwidthHistoryParams {
  asset_id?: Uuid
  range?: TimeRange
}
