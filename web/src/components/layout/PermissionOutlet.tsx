import { Outlet, useMatches } from 'react-router'

import { ForbiddenScreen } from '@/components/auth/ForbiddenScreen'
import { ModuleDisabledScreen } from '@/components/auth/ModuleDisabledScreen'
import { useFeatures } from '@/lib/hooks/useFeatures'
import { usePermissions } from '@/lib/hooks/usePermission'
import { hasAllPermissions, hasAnyPermission } from '@/lib/permissions'
import { isRouteHandle } from '@/lib/routing'

/**
 * <Outlet /> that enforces `handle.permission` and `handle.feature` of every
 * matched route. A module is only reported off once the settings are known,
 * so a deep link never flashes the "disabled" page.
 */
export function PermissionOutlet() {
  const matches = useMatches()
  const granted = usePermissions()
  const features = useFeatures()
  const allowed = matches.every((m) => {
    if (!isRouteHandle(m.handle) || m.handle.permission === undefined) return true
    return m.handle.permissionMode === 'any'
      ? hasAnyPermission(granted, m.handle.permission)
      : hasAllPermissions(granted, m.handle.permission)
  })
  if (!allowed) return <ForbiddenScreen />
  const disabled =
    features.ready &&
    matches.some(
      (m) =>
        isRouteHandle(m.handle) &&
        m.handle.feature !== undefined &&
        !features.enabled(m.handle.feature),
    )
  return disabled ? <ModuleDisabledScreen /> : <Outlet />
}
