import type { RouteObject } from 'react-router'

import type { RouteHandle } from '@/lib/routing'

/** /profile (every signed-in user; also where 2FA enrolment is forced). */
export const routes: RouteObject[] = [
  {
    path: 'profile',
    handle: { crumb: 'profile:profile.title' } satisfies RouteHandle,
    lazy: async () => ({ Component: (await import('./pages/ProfilePage')).ProfilePage }),
  },
]
