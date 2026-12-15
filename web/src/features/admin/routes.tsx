import { Navigate, type RouteObject } from 'react-router'

import { PERMISSIONS } from '@/lib/permissions'
import type { RouteHandle } from '@/lib/routing'

/** /admin/users, /admin/roles, /admin/tokens, /admin/audit (/admin → users). */
export const routes: RouteObject[] = [
  {
    path: 'admin',
    handle: { crumb: 'admin:title' } satisfies RouteHandle,
    children: [
      { index: true, element: <Navigate to="users" replace /> },
      {
        path: 'users',
        handle: {
          crumb: 'admin:users.title',
          permission: PERMISSIONS.usersRead,
        } satisfies RouteHandle,
        lazy: async () => ({ Component: (await import('./pages/UsersPage')).UsersPage }),
      },
      {
        path: 'roles',
        handle: {
          crumb: 'admin:roles.title',
          permission: PERMISSIONS.usersRead,
        } satisfies RouteHandle,
        lazy: async () => ({ Component: (await import('./pages/RolesPage')).RolesPage }),
      },
      {
        // Every signed-in user manages their own tokens here; users:read shows everyone's.
        path: 'tokens',
        handle: { crumb: 'admin:tokens.title' } satisfies RouteHandle,
        lazy: async () => ({ Component: (await import('./pages/TokensPage')).TokensPage }),
      },
      {
        path: 'audit',
        handle: {
          crumb: 'admin:audit.title',
          permission: PERMISSIONS.auditRead,
        } satisfies RouteHandle,
        lazy: async () => ({ Component: (await import('./pages/AuditLogPage')).AuditLogPage }),
      },
    ],
  },
]
