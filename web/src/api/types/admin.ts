/** docs/api.md §2: users, roles, API tokens and audit log. */
import type { IP, ListParams, Locale, Timestamp, Uuid } from './common'

export interface Role {
  id: Uuid
  name: string
  description: string
  permissions: string[]
  is_system: boolean
  user_count: number
  created_at: Timestamp
  updated_at: Timestamp
}

/** Entry of the permission catalog (`GET /permissions`). */
export interface Permission {
  key: string
  group: string
  description: string
}

export type ApiTokenKind = 'api' | 'kiosk'

export interface ApiToken {
  id: Uuid
  name: string
  kind: ApiTokenKind
  token_prefix: string
  permissions: string[]
  user: { id: Uuid; username: string }
  expires_at: Timestamp | null
  last_used_at: Timestamp | null
  last_used_ip: IP | null
  revoked_at: Timestamp | null
  created_at: Timestamp
}

export type AuditActorType = 'user' | 'api_token' | 'agent' | 'system' | 'anonymous'

export interface AuditEntry {
  id: number
  occurred_at: Timestamp
  actor_type: AuditActorType
  actor_id: string
  actor_label: string
  action: string
  target_type: string
  target_id: string
  ip: IP | null
  success: boolean
  metadata: Record<string, unknown>
}

/** Columns `GET /users` sorts by (server allow-list). */
export type UserSortField = 'username' | 'email' | 'display_name' | 'created_at' | 'last_login_at'

/** `GET /users?sort`: a field, `-` prefixed for descending (default `username`). */
export type UserSort = UserSortField | `-${UserSortField}`

/** `GET /users` query. */
export interface UserListParams extends Omit<ListParams, 'sort'> {
  role_id?: Uuid
  is_active?: boolean
  sort?: UserSort
}

/** `POST /users`. */
export interface CreateUserRequest {
  email: string
  username: string
  display_name: string
  password: string
  role_id: Uuid
  must_change_password?: boolean
}

/** `PATCH /users/{id}`. */
export interface UpdateUserRequest {
  email?: string
  username?: string
  display_name?: string
  role_id?: Uuid
  is_active?: boolean
  locale?: Locale
}

/** `POST /users/{id}/reset-password`. */
export interface ResetPasswordRequest {
  new_password: string
  must_change_password: boolean
}

/** `POST /roles`. */
export interface CreateRoleRequest {
  name: string
  description: string
  permissions: string[]
}

/** `PATCH /roles/{id}`. */
export type UpdateRoleRequest = Partial<CreateRoleRequest>

/** `GET /tokens` query (`user_id` of others needs users:read). */
export interface TokenListParams {
  user_id?: Uuid
}

/** `POST /tokens` (session only). */
export interface CreateTokenRequest {
  name: string
  kind: ApiTokenKind
  permissions: string[]
  /** 1..3650; null or omitted = never expires. */
  expires_in_days?: number | null
}

/** `POST /tokens` response. The secret is shown once. */
export interface CreateTokenResponse {
  token: ApiToken
  /** `idt_…` */
  secret: string
  /** `/tv#token=idt_…`, kiosk tokens only. */
  kiosk_url?: string
}

/** `GET /audit` query. */
export interface AuditListParams {
  actor_type?: AuditActorType
  actor_id?: string
  action?: string
  target_type?: string
  target_id?: string
  success?: boolean
  from?: Timestamp
  to?: Timestamp
  limit?: number
  offset?: number
}
