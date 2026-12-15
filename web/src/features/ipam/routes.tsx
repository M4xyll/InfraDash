import type { RouteObject } from 'react-router'

import { PERMISSIONS } from '@/lib/permissions'
import type { RouteHandle } from '@/lib/routing'

/** /ipam and /ipam/subnets/:id. */
export const routes: RouteObject[] = [
  {
    path: 'ipam',
    handle: { crumb: 'ipam:ipam.title', permission: PERMISSIONS.ipamRead } satisfies RouteHandle,
    children: [
      {
        index: true,
        lazy: async () => ({ Component: (await import('./pages/IpamPage')).IpamPage }),
      },
      {
        path: 'subnets/:id',
        handle: { crumb: 'ipam:subnet.title' } satisfies RouteHandle,
        lazy: async () => ({ Component: (await import('./pages/SubnetPage')).SubnetPage }),
      },
    ],
  },
]
