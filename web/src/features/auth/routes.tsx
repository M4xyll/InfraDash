import type { RouteObject } from 'react-router'

/** Public authentication routes (/login, /login/2fa, /setup). */
export const routes: RouteObject[] = [
  {
    path: 'login',
    lazy: async () => ({ Component: (await import('./pages/LoginPage')).LoginPage }),
  },
  {
    path: 'login/2fa',
    lazy: async () => ({ Component: (await import('./pages/TwoFactorPage')).TwoFactorPage }),
  },
  {
    path: 'setup',
    lazy: async () => ({ Component: (await import('./pages/SetupPage')).SetupPage }),
  },
]
