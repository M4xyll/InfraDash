import type { RouteObject } from 'react-router'

import { PERMISSIONS } from '@/lib/permissions'
import type { RouteHandle } from '@/lib/routing'

const read = PERMISSIONS.assetsRead

/** /servers, /vms, /containers, /assets/:id, /locations. */
export const routes: RouteObject[] = [
  {
    path: 'servers',
    handle: { crumb: 'inventory:servers.title', permission: read } satisfies RouteHandle,
    lazy: async () => ({ Component: (await import('./pages/ServersPage')).ServersPage }),
  },
  {
    path: 'vms',
    handle: { crumb: 'inventory:vms.title', permission: read } satisfies RouteHandle,
    lazy: async () => ({
      Component: (await import('./pages/VirtualMachinesPage')).VirtualMachinesPage,
    }),
  },
  {
    path: 'containers',
    handle: { crumb: 'inventory:containers.title', permission: read } satisfies RouteHandle,
    lazy: async () => ({ Component: (await import('./pages/ContainersPage')).ContainersPage }),
  },
  {
    // Detail of any kind; once loaded, the page swaps this crumb for the
    // asset's path ("Servers › pve › web") with useTopbarTrail.
    path: 'assets/:id',
    handle: { crumb: 'inventory:asset.title', permission: read } satisfies RouteHandle,
    lazy: async () => ({ Component: (await import('./pages/AssetDetailPage')).AssetDetailPage }),
  },
  {
    path: 'locations',
    handle: { crumb: 'inventory:locations.title', permission: read } satisfies RouteHandle,
    lazy: async () => ({ Component: (await import('./pages/LocationsPage')).LocationsPage }),
  },
]
