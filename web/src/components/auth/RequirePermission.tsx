import type { ReactNode } from 'react'

import { usePermission } from '@/lib/hooks/usePermission'
import type { PermissionRequirement } from '@/lib/permissions'

import { ForbiddenScreen } from './ForbiddenScreen'

export interface RequirePermissionProps {
  perm: PermissionRequirement
  mode?: 'all' | 'any'
  /** Defaults to the 403 screen. */
  fallback?: ReactNode
  children: ReactNode
}

/**
 * Page-level gate: renders the 403 screen when the permission is missing.
 * Routes usually declare `handle.permission` instead (enforced by the shell);
 * use this for sections inside a page.
 */
export function RequirePermission({
  perm,
  mode = 'all',
  fallback,
  children,
}: RequirePermissionProps) {
  return usePermission(perm, mode) ? children : (fallback ?? <ForbiddenScreen />)
}
