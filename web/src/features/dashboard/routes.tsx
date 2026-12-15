import type { RouteObject } from 'react-router'

import { PERMISSIONS } from '@/lib/permissions'
import type { RouteHandle } from '@/lib/routing'

/** Dashboard: the index route of the app shell ("/"). */
export const routes: RouteObject[] = [
  {
    index: true,
    handle: {
      crumb: 'dashboard:dashboard.title',
      permission: PERMISSIONS.overviewRead,
    } satisfies RouteHandle,
    lazy: async () => ({ Component: (await import('./pages/DashboardPage')).DashboardPage }),
  },
]
