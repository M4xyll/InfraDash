import type { RouteObject } from 'react-router'

/**
 * /tv: rendered outside the app shell, behind TvGate (session or kiosk
 * token, overview:read).
 */
export const routes: RouteObject[] = [
  {
    path: 'tv',
    lazy: async () => ({ Component: (await import('./pages/TvPage')).TvPage }),
  },
]
