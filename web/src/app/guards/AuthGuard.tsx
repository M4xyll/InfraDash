import type { ReactNode } from 'react'
import { Navigate, useLocation } from 'react-router'

import { hasCode, hasStatus } from '@/api/errors'
import { useMe, useSetupStatus } from '@/features/auth/api'
import { LazyChangePasswordDialog } from '@/features/auth/components/LazyChangePasswordDialog'

import { ConnectionErrorScreen } from '../pages/ConnectionErrorScreen'
import { FullScreenLoader } from '../pages/FullScreenLoader'
import { decideAuth } from './authDecision'

/** Gate of the authenticated app (see decideAuth for the rules). */
export function AuthGuard({ children }: { children: ReactNode }) {
  const { pathname, search } = useLocation()
  const me = useMe()
  const unauthenticated = hasStatus(me.error, 401) && !hasCode(me.error, 'mfa_required') && !me.data
  const setup = useSetupStatus({ enabled: unauthenticated })
  const decision = decideAuth({
    pathname,
    search,
    me: { status: me.status, data: me.data, error: me.error },
    setup: { status: setup.status, needsSetup: setup.data?.needs_setup },
  })

  switch (decision.kind) {
    case 'loading':
      return <FullScreenLoader />
    case 'redirect':
      return <Navigate to={decision.to} replace />
    case 'error':
      return (
        <ConnectionErrorScreen
          error={decision.error}
          onRetry={() => void me.refetch()}
          retrying={me.isFetching}
        />
      )
    case 'allow':
      return (
        <>
          {children}
          {decision.mustChangePassword ? <LazyChangePasswordDialog open blocking /> : null}
        </>
      )
  }
}
