import type { RouteObject } from 'react-router'

import { PERMISSIONS } from '@/lib/permissions'
import type { RouteHandle } from '@/lib/routing'

/** /monitoring, /monitoring/events and /monitoring/:id. */
export const routes: RouteObject[] = [
  {
    path: 'monitoring',
    handle: {
      crumb: 'monitoring:monitors.title',
      permission: PERMISSIONS.monitoringRead,
    } satisfies RouteHandle,
    children: [
      {
        index: true,
        lazy: async () => ({ Component: (await import('./pages/MonitorsPage')).MonitorsPage }),
      },
      {
        path: 'events',
        handle: { crumb: 'monitoring:events.title' } satisfies RouteHandle,
        lazy: async () => ({
          Component: (await import('./pages/StatusEventsPage')).StatusEventsPage,
        }),
      },
      {
        path: ':id',
        handle: { crumb: 'monitoring:monitor.title' } satisfies RouteHandle,
        lazy: async () => ({
          Component: (await import('./pages/MonitorDetailPage')).MonitorDetailPage,
        }),
      },
    ],
  },
]
