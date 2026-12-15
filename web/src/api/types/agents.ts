/** docs/api.md §6: agents, enrollment and installation. */
import type { AssetRef, IP, NamedRef, Timestamp, Uuid } from './common'

export type AgentStatus = 'active' | 'revoked'

export interface Agent {
  id: Uuid
  asset: AssetRef
  status: AgentStatus
  online: boolean
  version: string
  protocol_version: number
  os: string
  arch: string
  hostname: string
  capabilities: string[]
  report_interval_seconds: number
  collect_docker: boolean
  collect_proxmox: boolean
  last_seen_at: Timestamp | null
  last_ip: IP | null
  last_inventory_at: Timestamp | null
  created_at: Timestamp
  updated_at: Timestamp
}

export type EnrollmentTokenState = 'active' | 'expired' | 'exhausted' | 'revoked'

export interface EnrollmentToken {
  id: Uuid
  name: string
  token_prefix: string
  asset: AssetRef | null
  asset_kind: 'server' | 'vm'
  parent_asset: AssetRef | null
  location: NamedRef | null
  max_uses: number
  use_count: number
  expires_at: Timestamp
  revoked_at: Timestamp | null
  created_at: Timestamp
  state: EnrollmentTokenState
}

export interface InstallInfo {
  server_url: string
  script_url: string
  version: string
  binaries: { os: string; arch: string; binary: string; sha256: string; size: number }[]
}

export interface InstallCommands {
  command: string
  premium_command: string
  uninstall_command: string
}

/** `GET /agents` query. */
export interface AgentListParams {
  status?: AgentStatus
  online?: boolean
  q?: string
  limit?: number
  offset?: number
}

/** `PATCH /agents/{id}`. */
export interface UpdateAgentRequest {
  report_interval_seconds?: number
  collect_docker?: boolean
  collect_proxmox?: boolean
}

/** `GET /agents/enrollment-tokens` query. */
export interface EnrollmentTokenListParams {
  include_inactive?: boolean
}

/** `POST /agents/enrollment-tokens`. */
export interface CreateEnrollmentTokenRequest {
  name?: string
  asset_id?: Uuid | null
  asset_kind?: 'server' | 'vm'
  parent_asset_id?: Uuid | null
  location_id?: Uuid | null
  /** 1..1000, default 1 */
  max_uses?: number
  /** 1..720, default 24 */
  expires_in_hours?: number
}

/** `POST /agents/enrollment-tokens` response. The secret is shown once. */
export interface CreateEnrollmentTokenResponse {
  token: EnrollmentToken
  /** `ide_…` */
  secret: string
  install: InstallCommands
}
