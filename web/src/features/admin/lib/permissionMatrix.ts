import type { Permission } from '@/api/types'
import { PERMISSIONS } from '@/lib/permissions'

/**
 * Pure logic behind the permission matrix (role editor, token picker):
 * grouping of the catalog, read/write columns, implied permissions and
 * summaries. Mirrors the server rules of internal/server/identity.
 */

/** Column of a permission: derived from its suffix ("assets:write" → write). */
export type PermissionLevel = 'read' | 'write' | 'other'

/** One row of the matrix: a catalog group and its permissions by column. */
export interface PermissionGroup {
  /** Catalog group name ("inventory", "network"...). */
  id: string
  /** Every permission of the group, in catalog order. */
  permissions: Permission[]
  read: string[]
  write: string[]
  other: string[]
}

/** Checkbox state of a set of permissions. */
export type CheckState = boolean | 'indeterminate'

/** Level of a permission key from its suffix. */
export function permissionLevel(key: string): PermissionLevel {
  if (key.endsWith(':read')) return 'read'
  if (key.endsWith(':write')) return 'write'
  return 'other'
}

/** Resource part of a key ("assets:write" → "assets"). */
function resourceOf(key: string): string {
  const i = key.lastIndexOf(':')
  return i === -1 ? key : key.slice(0, i)
}

/** Groups the catalog by `group`, keeping the catalog order of groups and keys. */
export function groupPermissions(catalog: readonly Permission[]): PermissionGroup[] {
  const groups = new Map<string, PermissionGroup>()
  for (const permission of catalog) {
    let group = groups.get(permission.group)
    if (!group) {
      group = { id: permission.group, permissions: [], read: [], write: [], other: [] }
      groups.set(permission.group, group)
    }
    group.permissions.push(permission)
    group[permissionLevel(permission.key)].push(permission.key)
  }
  return [...groups.values()]
}

/** Checked state of `keys`: true (all), false (none or empty), 'indeterminate'. */
export function checkState(selected: ReadonlySet<string>, keys: readonly string[]): CheckState {
  if (keys.length === 0) return false
  const count = keys.filter((k) => selected.has(k)).length
  if (count === 0) return false
  return count === keys.length ? true : 'indeterminate'
}

/**
 * Turns `keys` on or off and applies the implications between columns:
 * granting a write permission also grants the read permission of the same
 * resource (writing what you cannot see is useless), and revoking a read
 * permission revokes the matching write permission. `known` limits the
 * implied keys to the catalog (and to what the caller may grant).
 */
export function togglePermissions(
  selected: ReadonlySet<string>,
  keys: readonly string[],
  on: boolean,
  known: ReadonlySet<string>,
): Set<string> {
  const next = new Set(selected)
  for (const key of keys) {
    const resource = resourceOf(key)
    const level = permissionLevel(key)
    if (on) {
      next.add(key)
      const read = `${resource}:read`
      if (level === 'write' && known.has(read)) next.add(read)
    } else {
      next.delete(key)
      const write = `${resource}:write`
      if (level === 'read') next.delete(write)
    }
  }
  return next
}

/**
 * The list to send to the server: catalog order, '*' absorbs everything,
 * unknown keys (newer server) kept at the end so they are not silently lost.
 */
export function normalizeSelection(
  selected: ReadonlySet<string>,
  catalog: readonly Permission[],
): string[] {
  if (selected.has(PERMISSIONS.all)) return [PERMISSIONS.all]
  const ordered = catalog.map((p) => p.key).filter((k) => selected.has(k))
  const known = new Set(ordered)
  const unknown = [...selected].filter((k) => !known.has(k)).sort()
  return [...ordered, ...unknown]
}

/**
 * True when `granted` holds every permission of `perms` ("*" is only held
 * through "*"). Mirrors identity.IsSubset: a user can only hand out, or
 * manage accounts holding, permissions they have themselves.
 */
export function isSubsetOf(perms: readonly string[], granted: readonly string[]): boolean {
  if (granted.includes(PERMISSIONS.all)) return true
  return perms.every((p) => p !== PERMISSIONS.all && granted.includes(p))
}

/** Catalog keys the caller can grant (all of them with "*"). */
export function grantableKeys(
  catalog: readonly Permission[],
  granted: readonly string[],
): Set<string> {
  const all = granted.includes(PERMISSIONS.all)
  return new Set(catalog.map((p) => p.key).filter((k) => all || granted.includes(k)))
}

/** Short description of a permission set, for tables and cards. */
export interface PermissionSummary {
  /** full: "*"; none: empty; readOnly: only `:read` keys; custom: anything else. */
  kind: 'full' | 'none' | 'readOnly' | 'custom'
  /** Number of permissions (catalog size for "*"). */
  count: number
  /** Catalog size. */
  total: number
  /** Groups touched by the set, in catalog order. */
  groups: string[]
}

/** Summarises a permission list against the catalog. */
export function summarizePermissions(
  perms: readonly string[],
  catalog: readonly Permission[],
): PermissionSummary {
  const total = catalog.length
  if (perms.includes(PERMISSIONS.all)) {
    return {
      kind: 'full',
      count: total,
      total,
      groups: groupPermissions(catalog).map((g) => g.id),
    }
  }
  const set = new Set(perms)
  if (set.size === 0) return { kind: 'none', count: 0, total, groups: [] }
  const groups = groupPermissions(catalog)
    .filter((g) => g.permissions.some((p) => set.has(p.key)))
    .map((g) => g.id)
  const readOnly = [...set].every((k) => permissionLevel(k) === 'read')
  return { kind: readOnly ? 'readOnly' : 'custom', count: set.size, total, groups }
}

/** i18n-safe id of a permission key ("assets:read" → "assets_read"): ":" is the namespace separator. */
export function permissionI18nId(key: string): string {
  return key.replace(/[^a-z0-9_]/gi, '_')
}
