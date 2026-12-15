import type { RouteObject } from 'react-router'

import { PERMISSIONS } from '@/lib/permissions'
import type { RouteHandle } from '@/lib/routing'

/** /notifications (channels are part of monitoring permissions). */
export const routes: RouteObject[] = [
  {
    path: 'notifications',
    handle: {
      crumb: 'notifications:notifications.title',
      permission: PERMISSIONS.monitoringRead,
    } satisfies RouteHandle,
    lazy: async () => ({
      Component: (await import('./pages/NotificationsPage')).NotificationsPage,
    }),
  },
]
