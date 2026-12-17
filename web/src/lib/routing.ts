import type { Feature } from '@/lib/features'
import type { PermissionRequirement } from '@/lib/permissions'

/**
 * `handle` of InfraDash routes. Feature routes declare their breadcrumb and
 * required permission here; the shell enforces the permission (403 page) and
 * renders the breadcrumb in the top bar.
 *
 *   { path: 'servers', handle: { crumb: 'layout:nav.servers', permission: 'assets:read' } satisfies RouteHandle, lazy }
 */
export interface RouteHandle {
  /** i18n key of the breadcrumb label (namespace-qualified, e.g. 'inventory:servers.title'). */
  crumb?: string
  /** Permission(s) required to open the route (and its children). */
  permission?: PermissionRequirement
  /** With a list: require 'all' (default) or 'any' of them. */
  permissionMode?: 'all' | 'any'
  /** Optional module of the route: a "module disabled" page while it is switched off. */
  feature?: Feature
  /** Page spans the whole content area (no max width / padding), e.g. the topology canvas. */
  fullBleed?: boolean
}

/** Type guard for route handles. */
export function isRouteHandle(value: unknown): value is RouteHandle {
  return typeof value === 'object' && value !== null
}
