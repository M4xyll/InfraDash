import type { RouteObject } from 'react-router'

import { PERMISSIONS } from '@/lib/permissions'
import type { RouteHandle } from '@/lib/routing'

/** /topology: full-bleed canvas (no page padding, no max width). */
export const routes: RouteObject[] = [
  {
    path: 'topology',
    handle: {
      crumb: 'topology:topology.title',
      permission: PERMISSIONS.topologyRead,
      fullBleed: true,
    } satisfies RouteHandle,
    lazy: async () => ({ Component: (await import('./pages/TopologyPage')).TopologyPage }),
  },
]
