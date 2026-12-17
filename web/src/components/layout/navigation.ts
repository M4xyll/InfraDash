import {
  Activity,
  Bell,
  Container,
  DatabaseBackup,
  HardDrive,
  History,
  LayoutDashboard,
  MapPin,
  Monitor,
  Network,
  Plug,
  RadioTower,
  Radar,
  ScrollText,
  Server,
  Settings,
  ShieldCheck,
  Tv,
  Users,
  Waypoints,
  Zap,
  type LucideIcon,
} from 'lucide-react'
import { matchPath } from 'react-router'

import type { Feature } from '@/lib/features'
import { PERMISSIONS } from '@/lib/permissions'

export interface NavItem {
  id: string
  to: string
  /** i18n key (namespace layout). */
  labelKey: string
  icon: LucideIcon
  /** Read permission needed to see the item. */
  permission: string
  /** Optional module the item belongs to: hidden while it is switched off. */
  feature?: Feature
  /** Path patterns that mark the item active (default: `to` and its sub-paths). */
  activePatterns?: readonly string[]
  /** Path patterns that must NOT mark it active (more specific siblings). */
  excludePatterns?: readonly string[]
  /** Live badge source. */
  badge?: 'downAssets'
}

export interface NavGroup {
  id: string
  labelKey: string
  items: readonly NavItem[]
}

/**
 * Sidebar structure. Items are hidden when the user lacks `permission` or
 * when their optional module (`feature`) is switched off.
 */
export const NAV_GROUPS: readonly NavGroup[] = [
  {
    id: 'overview',
    labelKey: 'layout:nav.groups.overview',
    items: [
      {
        id: 'dashboard',
        to: '/',
        labelKey: 'layout:nav.dashboard',
        icon: LayoutDashboard,
        permission: PERMISSIONS.overviewRead,
        activePatterns: ['/'],
      },
      {
        id: 'tv',
        to: '/tv',
        labelKey: 'layout:nav.tv',
        icon: Tv,
        permission: PERMISSIONS.overviewRead,
      },
    ],
  },
  {
    id: 'infrastructure',
    labelKey: 'layout:nav.groups.infrastructure',
    items: [
      {
        id: 'topology',
        to: '/topology',
        labelKey: 'layout:nav.topology',
        icon: Waypoints,
        permission: PERMISSIONS.topologyRead,
      },
      {
        id: 'servers',
        to: '/servers',
        labelKey: 'layout:nav.servers',
        icon: Server,
        permission: PERMISSIONS.assetsRead,
      },
      {
        id: 'vms',
        to: '/vms',
        labelKey: 'layout:nav.vms',
        icon: Monitor,
        permission: PERMISSIONS.assetsRead,
      },
      {
        id: 'containers',
        to: '/containers',
        labelKey: 'layout:nav.containers',
        icon: Container,
        permission: PERMISSIONS.assetsRead,
      },
      {
        id: 'locations',
        to: '/locations',
        labelKey: 'layout:nav.locations',
        icon: MapPin,
        permission: PERMISSIONS.assetsRead,
      },
      {
        id: 'energy',
        to: '/energy',
        labelKey: 'layout:nav.energy',
        icon: Zap,
        permission: PERMISSIONS.energyRead,
        feature: 'energy',
      },
    ],
  },
  {
    id: 'network',
    labelKey: 'layout:nav.groups.network',
    items: [
      {
        id: 'ipam',
        to: '/ipam',
        labelKey: 'layout:nav.ipam',
        icon: Network,
        permission: PERMISSIONS.ipamRead,
      },
      {
        id: 'bandwidth',
        to: '/bandwidth',
        labelKey: 'layout:nav.bandwidth',
        icon: Activity,
        permission: PERMISSIONS.metricsRead,
      },
      {
        id: 'ddos',
        to: '/ddos',
        labelKey: 'layout:nav.ddos',
        icon: ShieldCheck,
        permission: PERMISSIONS.ddosRead,
        feature: 'ddos',
      },
    ],
  },
  {
    id: 'storage',
    labelKey: 'layout:nav.groups.storage',
    items: [
      {
        id: 'storage',
        to: '/storage',
        labelKey: 'layout:nav.storage',
        icon: HardDrive,
        permission: PERMISSIONS.storageRead,
      },
      {
        id: 'backups',
        to: '/backups',
        labelKey: 'layout:nav.backups',
        icon: DatabaseBackup,
        permission: PERMISSIONS.storageRead,
        feature: 'backups',
      },
    ],
  },
  {
    id: 'monitoring',
    labelKey: 'layout:nav.groups.monitoring',
    items: [
      {
        id: 'monitors',
        to: '/monitoring',
        labelKey: 'layout:nav.monitors',
        icon: Radar,
        permission: PERMISSIONS.monitoringRead,
        excludePatterns: ['/monitoring/events'],
        badge: 'downAssets',
      },
      {
        id: 'events',
        to: '/monitoring/events',
        labelKey: 'layout:nav.events',
        icon: History,
        permission: PERMISSIONS.monitoringRead,
      },
    ],
  },
  {
    id: 'administration',
    labelKey: 'layout:nav.groups.administration',
    items: [
      {
        id: 'agents',
        to: '/agents',
        labelKey: 'layout:nav.agents',
        icon: RadioTower,
        permission: PERMISSIONS.agentsRead,
      },
      {
        id: 'integrations',
        to: '/integrations',
        labelKey: 'layout:nav.integrations',
        icon: Plug,
        permission: PERMISSIONS.integrationsRead,
      },
      {
        id: 'notifications',
        to: '/notifications',
        labelKey: 'layout:nav.notifications',
        icon: Bell,
        permission: PERMISSIONS.monitoringRead,
      },
      {
        id: 'access',
        to: '/admin/users',
        labelKey: 'layout:nav.access',
        icon: Users,
        permission: PERMISSIONS.usersRead,
        activePatterns: ['/admin/users/*', '/admin/roles/*', '/admin/tokens/*'],
      },
      {
        id: 'audit',
        to: '/admin/audit',
        labelKey: 'layout:nav.audit',
        icon: ScrollText,
        permission: PERMISSIONS.auditRead,
      },
      {
        id: 'settings',
        to: '/settings',
        labelKey: 'layout:nav.settings',
        icon: Settings,
        permission: PERMISSIONS.settingsRead,
      },
    ],
  },
]

/** Whether a nav item is active for the current pathname. */
export function isNavItemActive(item: NavItem, pathname: string): boolean {
  if (item.excludePatterns?.some((p) => matchPath({ path: p, end: false }, pathname))) return false
  const patterns = item.activePatterns ?? [item.to === '/' ? '/' : `${item.to}/*`]
  return patterns.some((p) => matchPath({ path: p, end: p === '/' }, pathname) !== null)
}

/** Groups filtered by permission and module switches; empty groups are dropped. */
export function visibleNavGroups(
  can: (perm: string) => boolean,
  featureEnabled: (feature: Feature) => boolean = () => true,
): NavGroup[] {
  return NAV_GROUPS.map((g) => ({
    ...g,
    items: g.items.filter(
      (i) => can(i.permission) && (i.feature === undefined || featureEnabled(i.feature)),
    ),
  })).filter((g) => g.items.length > 0)
}
