import type { RouteObject } from 'react-router'

import { PERMISSIONS } from '@/lib/permissions'
import type { RouteHandle } from '@/lib/routing'

/** /settings. */
export const routes: RouteObject[] = [
  {
    path: 'settings',
    handle: {
      crumb: 'settings:title',
      permission: PERMISSIONS.settingsRead,
    } satisfies RouteHandle,
    lazy: async () => ({ Component: (await import('./pages/SettingsPage')).SettingsPage }),
  },
]
