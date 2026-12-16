/** docs/api.md §4: IPAM (subnets and addresses). */
import type { AssetRef, CIDR, IP, NamedRef, Source, Timestamp, Uuid } from './common'

export interface SubnetUsage {
  /** Decimal string (IPv6 safe). */
  size: string
  assigned: number
  reserved: number
  dhcp: number
  deprecated: number
  /** Decimal string (IPv6 safe). */
  free: string
  /** Decimal string (IPv6 safe). Present when the subnet has owned ranges. */
  not_ours?: string
  utilization_pct: number
}

/** One owned range of a subnet: only these addresses are ours to hand out. */
export interface SubnetRange {
  id: Uuid
  first: IP
  last: IP
  description: string
  created_at: Timestamp
}

export interface Subnet {
  id: Uuid
  cidr: CIDR
  version: 4 | 6
  name: string
  description: string
  location: NamedRef | null
  routed_to: AssetRef | null
  vlan_id: number | null
  gateway: IP | null
  dns_servers: IP[]
  is_public: boolean
  tags: string[]
  /** Smallest strictly containing subnet. */
  parent_subnet_id: Uuid | null
  /** Owned ranges; empty when every usable address is ours. */
  ranges: SubnetRange[]
  usage: SubnetUsage
  created_at: Timestamp
  updated_at: Timestamp
}

export type IPStatus = 'assigned' | 'reserved' | 'dhcp' | 'deprecated'

export interface IPAddress {
  id: Uuid
  address: IP
  version: 4 | 6
  status: IPStatus
  subnet: { id: Uuid; cidr: CIDR; name: string } | null
  asset: AssetRef | null
  interface_name: string
  is_primary: boolean
  dns_name: string
  mac: string
  description: string
  reserved_until: Timestamp | null
  source: Source
  created_at: Timestamp
  updated_at: Timestamp
}

export type SlotStatus = IPStatus | 'free' | 'network' | 'broadcast' | 'gateway' | 'not_ours'

export interface SubnetSlot {
  address: IP
  status: SlotStatus
  ip: IPAddress | null
}

/** Per-version block of `GET /ipam/summary`. */
export interface IpamVersionSummary {
  size: string
  assigned: number
  reserved: number
  dhcp: number
  free: string
  /** Decimal string (IPv6 safe). Present when owned ranges exist. */
  not_ours?: string
  utilization_pct: number
}

/** `GET /ipam/summary`. */
export interface IpamSummary {
  subnets: number
  addresses: number
  v4: IpamVersionSummary
  v6: IpamVersionSummary
  public_v4_assigned: number
}

/** `GET /ipam/subnets` query (sorted by cidr). */
export interface SubnetListParams {
  q?: string
  location_id?: Uuid
  version?: 4 | 6
  is_public?: boolean
  limit?: number
  offset?: number
}

/** `POST /ipam/subnets`. */
export interface CreateSubnetRequest {
  cidr: CIDR
  name?: string
  description?: string
  location_id?: Uuid | null
  routed_to_asset_id?: Uuid | null
  vlan_id?: number | null
  gateway?: IP | null
  dns_servers?: IP[]
  is_public?: boolean
  tags?: string[]
}

/** `PATCH /ipam/subnets/{id}` (cidr immutable). */
export type UpdateSubnetRequest = Omit<Partial<CreateSubnetRequest>, 'cidr'>

/** `GET /ipam/subnets/{id}/slots` query (`limit` ≤ 1024). */
export interface SubnetSlotsParams {
  offset?: number
  limit?: number
}

/** `GET /ipam/subnets/{id}/free`. */
export interface SubnetFreeParams {
  /** ≤ 256 */
  limit?: number
}

/** `POST /ipam/subnets/{id}/allocate`. */
export interface AllocateAddressRequest {
  status: 'assigned' | 'reserved'
  asset_id?: Uuid | null
  description?: string
  dns_name?: string
  is_primary?: boolean
}

/** `POST /ipam/subnets/{id}/ranges`. */
export interface CreateSubnetRangeRequest {
  first: IP
  last: IP
  description?: string
}

/** `GET /ipam/addresses` query. */
export interface AddressListParams {
  q?: string
  status?: IPStatus
  asset_id?: Uuid
  subnet_id?: Uuid
  version?: 4 | 6
  source?: Source
  limit?: number
  offset?: number
}

/** `POST /ipam/addresses`. `assigned` requires `asset_id`. */
export interface CreateAddressRequest {
  address: IP
  status: IPStatus
  asset_id?: Uuid | null
  interface_name?: string
  is_primary?: boolean
  dns_name?: string
  mac?: string
  description?: string
  reserved_until?: Timestamp | null
  /**
   * Record the address even though it is outside the owned ranges of its
   * subnet ("not ours"): a deliberate, confirmed exception.
   */
  override_owned?: boolean
}

/**
 * `PATCH /ipam/addresses/{id}`. Discovered rows (agent/proxmox) can only be
 * edited by converting them to manual in the same request (`source: 'manual'`).
 */
export type UpdateAddressRequest = Partial<CreateAddressRequest> & { source?: 'manual' }
