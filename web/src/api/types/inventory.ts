/** docs/api.md §3: locations and assets (servers, VMs, containers). */
import type { LiveMetrics } from './realtime'
import type {
  AssetKind,
  AssetRef,
  AssetStatus,
  IP,
  ListParams,
  NamedRef,
  Source,
  Timestamp,
  Uuid,
} from './common'

export type LocationKind = 'datacenter' | 'homelab' | 'office' | 'cloud' | 'colocation' | 'other'

export interface Location {
  id: Uuid
  name: string
  kind: LocationKind
  provider: string
  address: string
  city: string
  country_code: string
  notes: string
  asset_count: number
  created_at: Timestamp
  updated_at: Timestamp
}

export interface AgentBrief {
  id: Uuid
  status: 'active' | 'revoked'
  online: boolean
  version: string
  last_seen_at: Timestamp | null
}

export interface Asset {
  id: Uuid
  kind: AssetKind
  subtype: string
  parent_id: Uuid | null
  location_id: Uuid | null
  name: string
  hostname: string
  description: string
  tags: string[]
  provider: string
  os: string
  cpu_model: string
  cpu_cores: number | null
  memory_bytes: number | null
  disk_bytes: number | null
  bandwidth_capacity_mbps: number | null
  hypervisor: string
  image: string
  source: Source
  external_ref: string | null
  discovered_state: string
  status: AssetStatus
  status_reason: string
  status_changed_at: Timestamp | null
  maintenance: boolean
  /** False when the user disabled monitoring: neutral status, no alerts. */
  monitoring: boolean
  monthly_cost_cents: number | null
  currency: string
  management_url: string
  attributes: Record<string, string>
  /** Primary (or first) assigned IPv4, else IPv6. */
  primary_ip: IP | null
  agent: AgentBrief | null
  parent: AssetRef | null
  location: NamedRef | null
  children_count: number
  /** Latest live sample (≤ 5 min old) or null. */
  live: LiveMetrics | null
  created_at: Timestamp
  updated_at: Timestamp
}

export interface AssetInterface {
  name: string
  mac: string
  addresses: string[]
  mtu: number | null
  speed_mbps: number | null
  is_up: boolean
  is_uplink: boolean
  is_virtual: boolean
  rx_bps: number
  tx_bps: number
  updated_at: Timestamp
}

export interface AssetFilesystem {
  mountpoint: string
  device: string
  fstype: string
  total_bytes: number
  used_bytes: number
  updated_at: Timestamp
}

export interface AssetDetail extends Asset {
  /** Root first. */
  ancestors: AssetRef[]
  /** Direct children. */
  children: Asset[]
  interfaces: AssetInterface[]
  filesystems: AssetFilesystem[]
}
// Data owned by other modules is fetched through their own endpoints filtered
// by asset (each guarded by its own permission): /ipam/addresses?asset_id=,
// /monitors?asset_id=, /storage/pools?asset_id=, /storage/allocations?asset_id=,
// /backups/jobs?asset_id=, /metrics/assets/{id}, /bandwidth/history?asset_id=,
// /status/events?asset_id=, /ddos/events?asset_id= (docs/api.md section 3).

export interface TreeNode {
  id: Uuid
  kind: AssetKind
  subtype: string
  name: string
  status: AssetStatus
  children: TreeNode[]
}

/** `GET /assets/tree`. */
export interface AssetTree {
  locations: { location: Location; assets: TreeNode[] }[]
  unassigned: TreeNode[]
}

/** `GET /assets/tags` item. */
export interface AssetTagCount {
  tag: string
  count: number
}

/** `GET /locations` query. */
export type LocationListParams = Omit<ListParams, 'sort'>

/** `POST /locations`. */
export interface CreateLocationRequest {
  name: string
  kind: LocationKind
  provider?: string
  address?: string
  city?: string
  country_code?: string
  notes?: string
}

/** `PATCH /locations/{id}`. */
export type UpdateLocationRequest = Partial<CreateLocationRequest>

export type AssetSort =
  'name' | '-name' | 'status' | '-status' | 'created_at' | '-created_at' | 'kind'

/** `GET /assets` query. `parent_id: 'none'` returns roots only. */
export interface AssetListParams {
  kind?: AssetKind
  subtype?: string
  // eslint-disable-next-line @typescript-eslint/no-redundant-type-constituents -- documents the special value
  parent_id?: Uuid | 'none'
  location_id?: Uuid
  status?: AssetStatus
  tag?: string
  source?: Source
  q?: string
  sort?: AssetSort
  limit?: number
  offset?: number
}

/** Editable asset fields (`POST /assets`, `PATCH /assets/{id}`). */
export interface AssetWriteFields {
  subtype?: string
  parent_id?: Uuid | null
  location_id?: Uuid | null
  name?: string
  hostname?: string
  description?: string
  tags?: string[]
  provider?: string
  os?: string
  cpu_model?: string
  cpu_cores?: number | null
  memory_bytes?: number | null
  disk_bytes?: number | null
  bandwidth_capacity_mbps?: number | null
  hypervisor?: string
  image?: string
  maintenance?: boolean
  monitoring?: boolean
  monthly_cost_cents?: number | null
  currency?: string
  management_url?: string
  attributes?: Record<string, string>
}

/** `POST /assets`. */
export interface CreateAssetRequest extends AssetWriteFields {
  kind: AssetKind
  name: string
}

/** `PATCH /assets/{id}` (`kind` is immutable). */
export type UpdateAssetRequest = AssetWriteFields

/** SMART health of one physical disk (agent with the `smart` capability). */
export interface AssetSmartDisk {
  device: string
  model: string
  serial: string
  health: 'passed' | 'failed' | 'unknown'
  temperature_c: number | null
  power_on_hours: number | null
  last_test_type?: string
  last_test_status?: string
  last_test_hours?: number | null
  updated_at: Timestamp
}

/** One requested (or resolved) SMART self-test of an asset. */
export interface AssetSmartTest {
  id: Uuid
  device: string
  type: 'short' | 'long'
  status: 'requested' | 'done' | 'failed' | 'expired'
  requested_at: Timestamp
  result_at?: Timestamp | null
  result_status?: string
  result_hours?: number | null
}

/** `GET /assets/{id}/smart`. */
export interface AssetSmartSnapshot {
  disks: AssetSmartDisk[]
  tests: AssetSmartTest[]
}

/** `POST /assets/{id}/smart-tests`. */
export interface SmartTestRequest {
  device: string
  type: 'short' | 'long'
}

/** `GET /assets/tree` query. */
export interface AssetTreeParams {
  location_id?: Uuid
}
