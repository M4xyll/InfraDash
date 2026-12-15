import { queryRoots } from '@/api/queryKeys'
import type { AuditListParams, UserListParams } from '@/api/types'

/** Query keys of users (`['users', ...]`). */
export const userKeys = {
  all: queryRoots.users,
  list: (params: UserListParams) => [...queryRoots.users, 'list', params] as const,
  /** Every user, for pickers and the all-users token view. */
  directory: () => [...queryRoots.users, 'directory'] as const,
}

/** Query keys of roles (`['roles', ...]`). */
export const roleKeys = {
  all: queryRoots.roles,
  list: () => [...queryRoots.roles, 'list'] as const,
}

/** Query keys of the permission catalog (`['permissions', ...]`). */
export const permissionKeys = {
  all: queryRoots.permissions,
  catalog: () => [...queryRoots.permissions, 'catalog'] as const,
}

/** Query keys of API tokens (`['tokens', ...]`); `null` user = the caller. */
export const tokenKeys = {
  all: queryRoots.tokens,
  list: (userId: string | null) => [...queryRoots.tokens, 'list', { user_id: userId }] as const,
}

/** Query keys of the audit log (`['audit', ...]`). */
export const auditKeys = {
  all: queryRoots.audit,
  list: (params: AuditListParams) => [...queryRoots.audit, 'list', params] as const,
}
