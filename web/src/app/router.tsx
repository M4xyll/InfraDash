import { createBrowserRouter, type RouteObject } from 'react-router'

import { AppShell } from '@/components/layout/AppShell'
import { routes as adminRoutes } from '@/features/admin/routes'
import { routes as agentsRoutes } from '@/features/agents/routes'
import { routes as authRoutes } from '@/features/auth/routes'
import { routes as backupsRoutes } from '@/features/backups/routes'
import { routes as bandwidthRoutes } from '@/features/bandwidth/routes'
import { routes as dashboardRoutes } from '@/features/dashboard/routes'
import { routes as ddosRoutes } from '@/features/ddos/routes'
import { routes as energyRoutes } from '@/features/energy/routes'
import { routes as integrationsRoutes } from '@/features/integrations/routes'
import { routes as inventoryRoutes } from '@/features/inventory/routes'
import { routes as ipamRoutes } from '@/features/ipam/routes'
import { routes as monitoringRoutes } from '@/features/monitoring/routes'
import { routes as notificationsRoutes } from '@/features/notifications/routes'
import { routes as profileRoutes } from '@/features/profile/routes'
import { routes as settingsRoutes } from '@/features/settings/routes'
import { routes as storageRoutes } from '@/features/storage/routes'
import { routes as topologyRoutes } from '@/features/topology/routes'
import { routes as tvRoutes } from '@/features/tv/routes'

import { AuthGuard } from './guards/AuthGuard'
import { kioskLoader } from './guards/kiosk'
import { TvGate } from './guards/TvGate'
import { FullScreenLoader } from './pages/FullScreenLoader'
import { NotFoundPage } from './pages/NotFoundPage'
import { RouteErrorPage } from './pages/RouteErrorPage'
import { RootLayout } from './RootLayout'

/** Pages rendered inside the authenticated shell. */
const shellRoutes: RouteObject[] = [
  ...dashboardRoutes,
  ...topologyRoutes,
  ...inventoryRoutes,
  ...ipamRoutes,
  ...bandwidthRoutes,
  ...ddosRoutes,
  ...energyRoutes,
  ...storageRoutes,
  ...backupsRoutes,
  ...monitoringRoutes,
  ...agentsRoutes,
  ...integrationsRoutes,
  ...notificationsRoutes,
  ...adminRoutes,
  ...settingsRoutes,
  ...profileRoutes,
]

/** Development-only pages (removed from production builds). */
const devRoutes: RouteObject[] = import.meta.env.DEV
  ? [
      {
        path: 'dev/ui',
        lazy: async () => ({ Component: (await import('@/dev/StyleGuidePage')).StyleGuidePage }),
      },
    ]
  : []

/** The route tree (docs/api.md §10). */
export const routeTree: RouteObject[] = [
  {
    element: <RootLayout />,
    errorElement: <RouteErrorPage fullScreen />,
    hydrateFallbackElement: <FullScreenLoader />,
    children: [
      ...authRoutes,
      { loader: kioskLoader, element: <TvGate />, children: tvRoutes },
      {
        element: (
          <AuthGuard>
            <AppShell />
          </AuthGuard>
        ),
        children: [
          {
            errorElement: <RouteErrorPage />,
            children: [...shellRoutes, { path: '*', element: <NotFoundPage /> }],
          },
        ],
      },
      ...devRoutes,
    ],
  },
]

export const router = createBrowserRouter(routeTree)
