import {
  useQueries,
  useQuery,
  useMutation,
  useQueryClient,
  type UseQueryResult,
} from '@tanstack/react-query'

import { api } from '@/api/client'
import { queryRoots } from '@/api/queryKeys'
import type { Asset, AssetKind, BandwidthHistory, List, TimeRange } from '@/api/types'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import type { ExactUnlistedCounts, KindStatusLookup, UnlistedStatus } from './lib/composition'

/**
 * Query keys of the dashboard and TV views. The overview itself is the
 * foundation's shared `useOverview` (key `['overview']`).
 */
export const dashboardKeys = {
  /** Fleet total (servers only): same shape as the bandwidth page's key, no asset. */
  bandwidthHistory: (range: TimeRange) => [...queryRoots.bandwidth, 'history', { range }] as const,
  /** Number of assets of one kind in one status (list total with limit=1). */
  assetCount: (kind: AssetKind, status: UnlistedStatus) =>
    [...queryRoots.assets, 'count', { kind, status }] as const,
}

/** Refresh period of the history: live events extend it in between. */
const HISTORY_REFRESH_MS: Partial<Record<TimeRange, number>> = { '1h': 5 * 60_000 }

/**
 * `GET /bandwidth/history?range` [metrics:read]: total of the servers. Disabled
 * without the permission (kiosk tokens often only hold overview:read); the
 * charts then build up from live events alone.
 */
export function useFleetBandwidthHistory(range: TimeRange): {
  query: UseQueryResult<BandwidthHistory>
  allowed: boolean
} {
  const allowed = usePermission(PERMISSIONS.metricsRead)
  const query = useQuery({
    queryKey: dashboardKeys.bandwidthHistory(range),
    queryFn: ({ signal }) =>
      api.get<BandwidthHistory>('/bandwidth/history', { params: { range }, signal }),
    enabled: allowed,
    staleTime: 60_000,
    refetchInterval: HISTORY_REFRESH_MS[range] ?? 15 * 60_000,
  })
  return { query, allowed }
}

interface CountResult {
  kind: AssetKind
  status: UnlistedStatus
  total: number
}

/** Folds the per-kind counts into the shape `composeByKind` expects. */
function combineCounts(results: UseQueryResult<CountResult>[]): ExactUnlistedCounts {
  const counts: ExactUnlistedCounts = {}
  for (const r of results) {
    if (!r.data) continue
    const { kind, status, total } = r.data
    counts[kind] = { ...counts[kind], [status]: total }
  }
  return counts
}

/**
 * Exact unknown/maintenance counts for the (rare) lookups the overview cannot
 * answer, read as list totals. Skipped without assets:read: the composition
 * then shows a flagged estimate.
 */
export function useUnlistedCounts(lookups: readonly KindStatusLookup[]): ExactUnlistedCounts {
  const allowed = usePermission(PERMISSIONS.assetsRead)
  return useQueries({
    queries: lookups.map(({ kind, status }) => ({
      queryKey: dashboardKeys.assetCount(kind, status),
      queryFn: async ({ signal }: { signal: AbortSignal }): Promise<CountResult> => {
        const list = await api.get<List<Asset>>('/assets', {
          params: { kind, status, limit: 1 },
          signal,
        })
        return { kind, status, total: list.total }
      },
      enabled: allowed,
      staleTime: 30_000,
    })),
    combine: combineCounts,
  })
}

/**
 * `PATCH /assets/{id}` with `maintenance: true` [assets:write]: dismisses a
 * down whose outage is expected (planned works, known flap...). The asset
 * switches to the maintenance status, so it leaves the problems list and the
 * status summary stops counting it as a problem; the engine keeps recomputing
 * its real status underneath, which comes back as soon as maintenance ends.
 */
export function useDismissProblem() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id }: { id: string }) =>
      api.patch<Asset>(`/assets/${id}`, { maintenance: true }),
    onSuccess: () => {
      for (const root of [queryRoots.overview, queryRoots.assets, queryRoots.status]) {
        void queryClient.invalidateQueries({ queryKey: root })
      }
    },
  })
}
