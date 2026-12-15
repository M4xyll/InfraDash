import type { RouteObject } from 'react-router'

import { PERMISSIONS } from '@/lib/permissions'
import type { RouteHandle } from '@/lib/routing'

/** /agents. */
export const routes: RouteObject[] = [
  {
    path: 'agents',
    handle: {
      crumb: 'agents:agents.title',
      permission: PERMISSIONS.agentsRead,
    } satisfies RouteHandle,
    lazy: async () => ({ Component: (await import('./pages/AgentsPage')).AgentsPage }),
  },
]
