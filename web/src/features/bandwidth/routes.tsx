import type { RouteObject } from 'react-router'

import { PERMISSIONS } from '@/lib/permissions'
import type { RouteHandle } from '@/lib/routing'

/** /bandwidth. */
export const routes: RouteObject[] = [
  {
    path: 'bandwidth',
    handle: {
      crumb: 'bandwidth:bandwidth.title',
      permission: PERMISSIONS.metricsRead,
    } satisfies RouteHandle,
    lazy: async () => ({ Component: (await import('./pages/BandwidthPage')).BandwidthPage }),
  },
]
