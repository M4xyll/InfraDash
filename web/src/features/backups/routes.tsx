import type { RouteObject } from 'react-router'

import { PERMISSIONS } from '@/lib/permissions'
import type { RouteHandle } from '@/lib/routing'

/** /backups. */
export const routes: RouteObject[] = [
  {
    path: 'backups',
    handle: {
      crumb: 'backups:backups.title',
      permission: PERMISSIONS.storageRead,
      feature: 'backups',
    } satisfies RouteHandle,
    lazy: async () => ({ Component: (await import('./pages/BackupsPage')).BackupsPage }),
  },
]
