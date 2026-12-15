/** docs/api.md §5: storage pools, allocations, backup targets and jobs. */
import type { AssetRef, NamedRef, Source, Timestamp, Uuid } from './common'

export type PoolType =
  | 'local'
  | 'dir'
  | 'lvm'
  | 'lvm-thin'
  | 'zfs'
  | 'ceph'
  | 'nfs'
  | 'cifs'
  | 'iscsi'
  | 'btrfs'
  | 'san'
  | 'nas'
  | 'pbs'
  | 'other'

export interface StoragePool {
  id: Uuid
  asset: AssetRef | null
  location: NamedRef | null
  name: string
  type: PoolType
  total_bytes: number
  used_bytes: number
  free_bytes: number
  /** Sum of allocations. */
  allocated_bytes: number
  usage_pct: number
  /** allocated / total * 100 */
  overcommit_pct: number
  shared: boolean
  content: string[]
  enabled: boolean
  source: Source
  external_ref: string | null
  notes: string
  allocation_count: number
  created_at: Timestamp
  updated_at: Timestamp
}

export interface StorageAllocation {
  id: Uuid
  pool: NamedRef
  asset: AssetRef | null
  name: string
  size_bytes: number
  source: Source
  notes: string
  created_at: Timestamp
  updated_at: Timestamp
}

export interface StorageSummary {
  total_bytes: number
  used_bytes: number
  free_bytes: number
  allocated_bytes: number
  usage_pct: number
  overcommit_pct: number
  pools: number
  by_type: { type: PoolType; total_bytes: number; used_bytes: number; pools: number }[]
  backup: {
    total_bytes: number
    used_bytes: number
    free_bytes: number
    usage_pct: number
    targets: number
  }
  /** Pools above alerts.storage_warn_pct. */
  warnings: { pool_id: Uuid; name: string; usage_pct: number }[]
}

export type BackupTargetType =
  'pbs' | 'storage_box' | 's3' | 'nfs' | 'smb' | 'sftp' | 'server' | 'other'

export type CapacitySource = 'manual' | 'agent'

export interface BackupTarget {
  id: Uuid
  name: string
  type: BackupTargetType
  asset: AssetRef | null
  location: NamedRef | null
  provider: string
  endpoint: string
  capacity_source: CapacitySource
  mountpoint: string
  total_bytes: number
  used_bytes: number
  free_bytes: number
  usage_pct: number
  warn_threshold_pct: number
  jobs_count: number
  failed_jobs: number
  capacity_updated_at: Timestamp | null
  notes: string
  created_at: Timestamp
  updated_at: Timestamp
}

export type BackupStatus = 'success' | 'warning' | 'failed' | 'running' | 'unknown'

export interface BackupJob {
  id: Uuid
  target: NamedRef
  asset: AssetRef | null
  name: string
  schedule: string
  retention: string
  enabled: boolean
  last_run_at: Timestamp | null
  last_status: BackupStatus
  last_size_bytes: number | null
  last_message: string
  notes: string
  created_at: Timestamp
  updated_at: Timestamp
}

/** `GET /storage/pools` query. */
export interface PoolListParams {
  asset_id?: Uuid
  location_id?: Uuid
  type?: PoolType
  source?: Source
  q?: string
  limit?: number
  offset?: number
}

/** `POST /storage/pools`. */
export interface CreatePoolRequest {
  name: string
  type: PoolType
  asset_id?: Uuid | null
  location_id?: Uuid | null
  total_bytes: number
  used_bytes?: number
  shared?: boolean
  content?: string[]
  enabled?: boolean
  notes?: string
}

/** `PATCH /storage/pools/{id}` (discovered pools: only location_id, notes). */
export type UpdatePoolRequest = Partial<CreatePoolRequest>

/** `GET /storage/allocations` query. */
export interface AllocationListParams {
  pool_id?: Uuid
  asset_id?: Uuid
  limit?: number
  offset?: number
}

/** `POST /storage/allocations`. */
export interface CreateAllocationRequest {
  pool_id: Uuid
  asset_id?: Uuid | null
  name?: string
  size_bytes: number
  notes?: string
}

/** `PATCH /storage/allocations/{id}` (manual only). */
export type UpdateAllocationRequest = Partial<CreateAllocationRequest>

/** `GET /backups/targets` query. */
export interface BackupTargetListParams {
  q?: string
  type?: BackupTargetType
  limit?: number
  offset?: number
}

/** `POST /backups/targets`. */
export interface CreateBackupTargetRequest {
  name: string
  type: BackupTargetType
  asset_id?: Uuid | null
  location_id?: Uuid | null
  provider?: string
  endpoint?: string
  capacity_source: CapacitySource
  mountpoint?: string
  total_bytes?: number
  used_bytes?: number
  warn_threshold_pct?: number
  notes?: string
}

/** `PATCH /backups/targets/{id}`. */
export type UpdateBackupTargetRequest = Partial<CreateBackupTargetRequest>

/** `GET /backups/jobs` query. */
export interface BackupJobListParams {
  target_id?: Uuid
  asset_id?: Uuid
  status?: BackupStatus
  limit?: number
  offset?: number
}

/** `POST /backups/jobs`. */
export interface CreateBackupJobRequest {
  target_id: Uuid
  asset_id?: Uuid | null
  name: string
  schedule?: string
  retention?: string
  enabled?: boolean
  notes?: string
}

/** `PATCH /backups/jobs/{id}`. */
export type UpdateBackupJobRequest = Partial<CreateBackupJobRequest>

/** `POST /backups/jobs/{id}/report`. */
export interface BackupJobReportRequest {
  status: BackupStatus
  size_bytes?: number
  finished_at?: Timestamp
  message?: string
}
