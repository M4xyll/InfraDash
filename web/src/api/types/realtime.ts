/** docs/api.md §2 "Realtime" and architecture.md §7. */
import type { DDoSEvent } from './ddos'
import type { EnergyReading } from './energy'
import type { AssetKind, AssetStatus, Timestamp, Uuid } from './common'

export type RealtimeTopic = 'status' | 'inventory' | 'metrics' | 'ddos' | 'energy'

/** `POST /realtime/ticket`: one-time ticket, valid 30 s. */
export interface RealtimeTicket {
  ticket: string
  expires_at: Timestamp
}

/** Server → client event frame. */
export interface RealtimeMessage<T = unknown> {
  type: 'event'
  topic: RealtimeTopic
  event: string
  data: T
  at: Timestamp
}

/** Server → client keep-alive answer. */
export interface RealtimePong {
  type: 'pong'
}

export type RealtimeServerFrame = RealtimeMessage | RealtimePong

/** Client → server frames. */
export type RealtimeClientFrame =
  | { type: 'subscribe'; topics: RealtimeTopic[] }
  | { type: 'unsubscribe'; topics: RealtimeTopic[] }
  | { type: 'ping' }

export interface AssetStatusChanged {
  asset_id: Uuid
  kind: AssetKind
  name: string
  from: AssetStatus
  to: AssetStatus
  reason: string
}

export interface MonitorStatusChanged {
  monitor_id: Uuid
  asset_id: Uuid | null
  name: string
  from: string
  to: string
  error: string
}

export interface AgentConnectionChanged {
  agent_id: Uuid
  asset_id: Uuid
  online: boolean
}

export interface InventoryChanged {
  asset_id: Uuid
  kind: AssetKind
}

/** Latest live sample of an asset (`metrics.live`, `GET /metrics/live`). */
export interface LiveMetrics {
  asset_id: Uuid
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

/** `bandwidth.total`, published every 5 s. */
export interface BandwidthTotal {
  ts: Timestamp
  rx_bps: number
  tx_bps: number
  capacity_mbps: number
  usage_pct: number
}

/** Payload type of every realtime event, by event name. */
export interface RealtimeEventMap {
  'asset.status_changed': AssetStatusChanged
  'monitor.status_changed': MonitorStatusChanged
  'agent.connection_changed': AgentConnectionChanged
  'asset.created': InventoryChanged
  'asset.updated': InventoryChanged
  'asset.deleted': InventoryChanged
  'metrics.live': LiveMetrics
  'bandwidth.total': BandwidthTotal
  'ddos.event_started': DDoSEvent
  'ddos.event_updated': DDoSEvent
  'ddos.event_ended': DDoSEvent
  'energy.reading': EnergyReading
}

export type RealtimeEventName = keyof RealtimeEventMap

/** Topic that carries each event. */
export const REALTIME_EVENT_TOPIC: Record<RealtimeEventName, RealtimeTopic> = {
  'asset.status_changed': 'status',
  'monitor.status_changed': 'status',
  'agent.connection_changed': 'status',
  'asset.created': 'inventory',
  'asset.updated': 'inventory',
  'asset.deleted': 'inventory',
  'metrics.live': 'metrics',
  'bandwidth.total': 'metrics',
  'ddos.event_started': 'ddos',
  'ddos.event_updated': 'ddos',
  'ddos.event_ended': 'ddos',
  'energy.reading': 'energy',
}
