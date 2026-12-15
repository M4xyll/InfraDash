import type { RouteObject } from 'react-router'

import { PERMISSIONS } from '@/lib/permissions'
import type { RouteHandle } from '@/lib/routing'

/** /integrations. */
export const routes: RouteObject[] = [
  {
    path: 'integrations',
    handle: {
      crumb: 'integrations:integrations.title',
      permission: PERMISSIONS.integrationsRead,
    } satisfies RouteHandle,
    lazy: async () => ({ Component: (await import('./pages/IntegrationsPage')).IntegrationsPage }),
  },
]
