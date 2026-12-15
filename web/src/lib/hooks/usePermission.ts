import { useMe } from '@/features/auth/api'
import { hasAllPermissions, hasAnyPermission, type PermissionRequirement } from '@/lib/permissions'

/** Effective permissions of the current caller ([] while unknown). */
export function usePermissions(): readonly string[] {
  const { data } = useMe()
  return data?.permissions ?? EMPTY
}

const EMPTY: readonly string[] = []

/**
 * True when the caller holds the permission(s). With a list, ALL are
 * required unless `mode` is 'any'.
 */
export function usePermission(
  required: PermissionRequirement,
  mode: 'all' | 'any' = 'all',
): boolean {
  const granted = usePermissions()
  return mode === 'any' ? hasAnyPermission(granted, required) : hasAllPermissions(granted, required)
}
