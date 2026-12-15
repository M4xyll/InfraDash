import type { ReactNode } from 'react'

import { usePermission } from '@/lib/hooks/usePermission'
import type { PermissionRequirement } from '@/lib/permissions'

export interface CanProps {
  /** Permission key or list (see PERMISSIONS). */
  perm: PermissionRequirement
  /** With a list: require 'all' (default) or 'any'. */
  mode?: 'all' | 'any'
  /** Rendered when not allowed (default: nothing). */
  fallback?: ReactNode
  children: ReactNode
}

/**
 * Renders children only when the caller holds `perm`. Hides UI; the server
 * still enforces every permission.
 *
 *   <Can perm={PERMISSIONS.assetsWrite}><Button>Add server</Button></Can>
 */
export function Can({ perm, mode = 'all', fallback = null, children }: CanProps) {
  return usePermission(perm, mode) ? children : fallback
}
