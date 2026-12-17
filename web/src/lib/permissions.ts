/**
 * Permission keys (mirror of internal/server/identity/permissions.go) and
 * helpers. "*" grants everything.
 */
export const PERMISSIONS = {
  all: '*',
  overviewRead: 'overview:read',
  assetsRead: 'assets:read',
  assetsWrite: 'assets:write',
  ipamRead: 'ipam:read',
  ipamWrite: 'ipam:write',
  storageRead: 'storage:read',
  storageWrite: 'storage:write',
  monitoringRead: 'monitoring:read',
  monitoringWrite: 'monitoring:write',
  metricsRead: 'metrics:read',
  topologyRead: 'topology:read',
  topologyWrite: 'topology:write',
  agentsRead: 'agents:read',
  agentsWrite: 'agents:write',
  integrationsRead: 'integrations:read',
  integrationsWrite: 'integrations:write',
  ddosRead: 'ddos:read',
  energyRead: 'energy:read',
  energyWrite: 'energy:write',
  usersRead: 'users:read',
  usersWrite: 'users:write',
  auditRead: 'audit:read',
  settingsRead: 'settings:read',
  settingsWrite: 'settings:write',
} as const

export type PermissionKey = (typeof PERMISSIONS)[keyof typeof PERMISSIONS]

/** Accepts one permission or a list. */
export type PermissionRequirement = string | readonly string[]

/** True when `granted` contains `perm` or "*". */
export function hasPermission(
  granted: readonly string[] | null | undefined,
  perm: string,
): boolean {
  if (!granted || granted.length === 0) return false
  return granted.includes(PERMISSIONS.all) || granted.includes(perm)
}

/** True when every permission of `required` is granted (empty list → true). */
export function hasAllPermissions(
  granted: readonly string[] | null | undefined,
  required: PermissionRequirement,
): boolean {
  const list = typeof required === 'string' ? [required] : required
  return list.every((p) => hasPermission(granted, p))
}

/** True when at least one permission of `required` is granted (empty list → true). */
export function hasAnyPermission(
  granted: readonly string[] | null | undefined,
  required: PermissionRequirement,
): boolean {
  const list = typeof required === 'string' ? [required] : required
  if (list.length === 0) return true
  return list.some((p) => hasPermission(granted, p))
}
