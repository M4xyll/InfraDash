import { useQueryClient } from '@tanstack/react-query'
import { LogIn, MonitorX } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Navigate, Outlet, useLocation, useNavigate } from 'react-router'

import { hasCode, hasStatus } from '@/api/errors'
import { getAuthMode } from '@/api/session'
import { ForbiddenScreen } from '@/components/auth/ForbiddenScreen'
import { StatusScreen } from '@/components/layout/StatusScreen'
import { Button } from '@/components/ui/Button'
import { useMe } from '@/features/auth/api'
import { loginPath } from '@/features/auth/lib/nextParam'
import { hasPermission, PERMISSIONS } from '@/lib/permissions'
import { useRealtimeInvalidation } from '@/lib/realtime/invalidation'

import { ConnectionErrorScreen } from '../pages/ConnectionErrorScreen'
import { FullScreenLoader } from '../pages/FullScreenLoader'
import { clearKioskToken, parseKioskHash } from './kiosk'

/**
 * Layout route of /tv: authenticates with the signed-in session or with a
 * kiosk token (see kioskLoader), and renders the TV view full screen.
 */
export function TvGate() {
  const { t } = useTranslation()
  const location = useLocation()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const me = useMe()
  useRealtimeInvalidation(queryClient)

  // The loader already stored the token: drop it from the address bar.
  if (parseKioskHash(location.hash)) {
    return <Navigate to={{ pathname: location.pathname, search: location.search }} replace />
  }
  if (me.data) {
    return hasPermission(me.data.permissions, PERMISSIONS.overviewRead) ? (
      <Outlet />
    ) : (
      <ForbiddenScreen />
    )
  }
  if (me.status === 'pending') return <FullScreenLoader />
  if (hasCode(me.error, 'mfa_required'))
    return <Navigate to={loginPath('/tv', '/login/2fa')} replace />
  if (hasStatus(me.error, 401)) {
    if (getAuthMode().kind !== 'bearer') return <Navigate to={loginPath('/tv')} replace />
    return (
      <StatusScreen
        fullScreen
        icon={<MonitorX />}
        title={t('layout:kiosk.invalidTitle')}
        description={t('layout:kiosk.invalidDescription')}
        actions={
          <Button
            variant="primary"
            icon={<LogIn />}
            onClick={() => {
              clearKioskToken()
              void navigate(loginPath('/tv'), { replace: true })
            }}
          >
            {t('layout:kiosk.signIn')}
          </Button>
        }
      />
    )
  }
  return (
    <ConnectionErrorScreen
      error={me.error}
      onRetry={() => void me.refetch()}
      retrying={me.isFetching}
    />
  )
}
