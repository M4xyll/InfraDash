import type { RouteObject } from 'react-router'

import { PERMISSIONS } from '@/lib/permissions'
import type { RouteHandle } from '@/lib/routing'

/** /ddos. */
export const routes: RouteObject[] = [
  {
    path: 'ddos',
    handle: {
      crumb: 'ddos:ddos.title',
      permission: PERMISSIONS.ddosRead,
      feature: 'ddos',
    } satisfies RouteHandle,
    lazy: async () => ({ Component: (await import('./pages/DdosPage')).DdosPage }),
  },
]
