import { useMemo } from 'react'

import type { Me } from '@/api/types'
import { useMe } from '@/features/auth/api'
import { PERMISSIONS } from '@/lib/permissions'

import { isSubsetOf } from '../lib/permissionMatrix'

/** What the caller may hand out: the server rejects anything beyond their own permissions. */
export interface GrantContext {
  me: Me | undefined
  /** The caller's effective permissions. */
  permissions: readonly string[]
  /** The caller holds "*". */
  canGrantAll: boolean
  /** True when every permission of `perms` is held by the caller. */
  canGrant: (perms: readonly string[]) => boolean
}

const EMPTY: readonly string[] = []

/** The caller's grant rights (mirrors the server's canGrant guard). */
export function useGrantContext(): GrantContext {
  const { data: me } = useMe()
  const permissions = me?.permissions ?? EMPTY
  return useMemo(
    () => ({
      me,
      permissions,
      canGrantAll: permissions.includes(PERMISSIONS.all),
      canGrant: (perms: readonly string[]) => isSubsetOf(perms, permissions),
    }),
    [me, permissions],
  )
}
