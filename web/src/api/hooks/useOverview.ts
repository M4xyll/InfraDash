import { useQuery } from '@tanstack/react-query'

import { api } from '@/api/client'
import { queryKeys } from '@/api/queryKeys'
import type { Overview } from '@/api/types'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

/**
 * `GET /api/v1/overview` [overview:read]. Shared by the app shell (down
 * badge, fleet strip), the dashboard and the TV view: one cache entry,
 * refreshed by realtime `status`/`ddos` events and every 30 s.
 */
export function useOverview(options: { enabled?: boolean; refetchInterval?: number } = {}) {
  const allowed = usePermission(PERMISSIONS.overviewRead)
  return useQuery({
    queryKey: queryKeys.overview,
    queryFn: ({ signal }) => api.get<Overview>('/overview', { signal }),
    enabled: allowed && (options.enabled ?? true),
    staleTime: 10_000,
    refetchInterval: options.refetchInterval ?? 30_000,
  })
}
