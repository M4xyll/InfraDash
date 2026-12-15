import type { RouteObject } from 'react-router'

import { PERMISSIONS } from '@/lib/permissions'
import type { RouteHandle } from '@/lib/routing'

/** /storage and /storage/pools/:id. */
export const routes: RouteObject[] = [
  {
    path: 'storage',
    handle: {
      crumb: 'storage:storage.title',
      permission: PERMISSIONS.storageRead,
    } satisfies RouteHandle,
    children: [
      {
        index: true,
        lazy: async () => ({ Component: (await import('./pages/StoragePage')).StoragePage }),
      },
      {
        path: 'pools/:id',
        handle: { crumb: 'storage:pool.title' } satisfies RouteHandle,
        lazy: async () => ({
          Component: (await import('./pages/StoragePoolPage')).StoragePoolPage,
        }),
      },
    ],
  },
]
