import { useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'

import { queryKeys } from '@/api/queryKeys'
import { setUnauthorizedHandler, subscribeAuthMode } from '@/api/session'

/**
 * Keeps the `me` query consistent with the API client:
 * - a 401 on any data endpoint (session expired) re-checks Me, which makes
 *   the AuthGuard redirect to /login;
 * - switching between session and kiosk-token auth refetches Me.
 */
export function SessionSync() {
  const queryClient = useQueryClient()
  useEffect(() => {
    setUnauthorizedHandler(() => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.me })
    })
    const unsubscribe = subscribeAuthMode(() => {
      void queryClient.resetQueries({ queryKey: queryKeys.me })
    })
    return () => {
      setUnauthorizedHandler(null)
      unsubscribe()
    }
  }, [queryClient])
  return null
}
