import type { RouteObject } from 'react-router'

import { PERMISSIONS } from '@/lib/permissions'
import type { RouteHandle } from '@/lib/routing'

/**
 * /energy, /energy/pdus, /energy/tariffs. Permission and module switch sit
 * on the parent so they guard every page; the children only add their crumb.
 */
export const routes: RouteObject[] = [
  {
    path: 'energy',
    handle: {
      crumb: 'energy:title',
      permission: PERMISSIONS.energyRead,
      feature: 'energy',
    } satisfies RouteHandle,
    children: [
      {
        index: true,
        lazy: async () => ({
          Component: (await import('./pages/EnergyOverviewPage')).EnergyOverviewPage,
        }),
      },
      {
        path: 'pdus',
        handle: { crumb: 'energy:pdus.title' } satisfies RouteHandle,
        lazy: async () => ({ Component: (await import('./pages/EnergyPdusPage')).EnergyPdusPage }),
      },
      {
        path: 'tariffs',
        handle: { crumb: 'energy:tariffs.title' } satisfies RouteHandle,
        lazy: async () => ({
          Component: (await import('./pages/EnergyTariffsPage')).EnergyTariffsPage,
        }),
      },
    ],
  },
]
