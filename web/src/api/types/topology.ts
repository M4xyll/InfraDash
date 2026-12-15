/** docs/api.md §9 "topology". */
import type { AssetStatus, IP, Timestamp, Uuid } from './common'

export type TopoNodeType =
  'internet' | 'location' | 'server' | 'vm' | 'container' | 'backup_target' | 'storage_pool'

export interface TopoNodeData {
  subtype?: string
  primary_ip?: IP
  rx_bps?: number
  tx_bps?: number
  cpu_pct?: number
  mem_pct?: number
  capacity_mbps?: number
  usage_pct?: number
  children_count?: number
  agent_online?: boolean
  tags?: string[]
}

export interface TopoNode {
  /** "<type>:<uuid>" or "internet". */
  id: string
  type: TopoNodeType
  ref_id: Uuid | null
  label: string
  sublabel: string
  status: AssetStatus | null
  /** Id of the grouping/containment parent. */
  parent: string | null
  data: TopoNodeData
}

export type TopoEdgeType = 'contains' | 'hosts' | 'uplink' | 'backup' | 'storage'

export interface TopoEdge {
  id: string
  source: string
  target: string
  type: TopoEdgeType
  data: { rx_bps?: number; tx_bps?: number }
}

export interface TopologyGraph {
  nodes: TopoNode[]
  edges: TopoEdge[]
  generated_at: Timestamp
}

export interface TopologyViewport {
  x: number
  y: number
  zoom: number
}

export interface TopologyLayout {
  id: Uuid
  name: string
  is_default: boolean
  positions: Record<string, { x: number; y: number }>
  viewport: TopologyViewport
  options: Record<string, unknown>
  updated_at: Timestamp
  created_at: Timestamp
}

export type TopologyInclude = 'containers' | 'backups' | 'storage'

/** `GET /topology/graph` query; `include` is sent comma-separated. */
export interface TopologyGraphParams {
  include?: string
  location_id?: Uuid
}

/** `POST /topology/layouts`; `PUT` is a full replace with the same shape. */
export interface SaveTopologyLayoutRequest {
  name: string
  is_default?: boolean
  /** ≤ 10 000 entries. */
  positions: Record<string, { x: number; y: number }>
  viewport: TopologyViewport
  options?: Record<string, unknown>
}
