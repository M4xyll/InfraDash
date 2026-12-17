import type { AssetKind } from '@/api/types'
import type { Feature } from '@/lib/features'
import { hasPermission, PERMISSIONS } from '@/lib/permissions'

/** Tabs of the asset detail page, in display order. */
export const DETAIL_TABS = [
  'overview',
  'metrics',
  'children',
  'network',
  'storage',
  'backups',
  'monitoring',
  'energy',
] as const

export type DetailTab = (typeof DETAIL_TABS)[number]

/**
 * Tabs shown for an asset: each related tab needs the read permission of
 * the module owning its data (and the module switched on), "children" only
 * exists for hosts and "energy" for servers (guests draw from their host).
 */
export function visibleTabs(
  kind: AssetKind,
  granted: readonly string[],
  featureEnabled: (feature: Feature) => boolean = () => true,
): DetailTab[] {
  const can = (perm: string) => hasPermission(granted, perm)
  return DETAIL_TABS.filter((tab) => {
    switch (tab) {
      case 'overview':
        return true
      case 'metrics':
        return can(PERMISSIONS.metricsRead)
      case 'children':
        return kind !== 'container'
      case 'network':
        return can(PERMISSIONS.ipamRead) || can(PERMISSIONS.metricsRead)
      case 'storage':
        return can(PERMISSIONS.storageRead)
      case 'backups':
        return can(PERMISSIONS.storageRead) && featureEnabled('backups')
      case 'monitoring':
        return can(PERMISSIONS.monitoringRead)
      case 'energy':
        return kind === 'server' && can(PERMISSIONS.energyRead) && featureEnabled('energy')
    }
  })
}

/** Narrows the `tab` URL value to a visible tab (default overview). */
export function parseTab(value: string | null | undefined, tabs: readonly DetailTab[]): DetailTab {
  return (tabs as readonly string[]).includes(value ?? '') ? (value as DetailTab) : 'overview'
}
