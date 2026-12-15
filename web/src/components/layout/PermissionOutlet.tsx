import { Outlet, useMatches } from 'react-router'

import { ForbiddenScreen } from '@/components/auth/ForbiddenScreen'
import { usePermissions } from '@/lib/hooks/usePermission'
import { hasAllPermissions, hasAnyPermission } from '@/lib/permissions'
import { isRouteHandle } from '@/lib/routing'

/** <Outlet /> that enforces `handle.permission` of every matched route. */
export function PermissionOutlet() {
  const matches = useMatches()
  const granted = usePermissions()
  const allowed = matches.every((m) => {
    if (!isRouteHandle(m.handle) || m.handle.permission === undefined) return true
    return m.handle.permissionMode === 'any'
      ? hasAnyPermission(granted, m.handle.permission)
      : hasAllPermissions(granted, m.handle.permission)
  })
  return allowed ? <Outlet /> : <ForbiddenScreen />
}
