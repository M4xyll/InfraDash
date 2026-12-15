import { keepPreviousData, useQuery } from '@tanstack/react-query'

import { api } from '@/api/client'
import { queryRoots } from '@/api/queryKeys'
import type { List, StatusEvent, StatusEventListParams, StatusSummary } from '@/api/types'

/**
 * Query keys of the status views, under the `status` root: the realtime
 * `status` topic refreshes them on every asset or monitor transition.
 */
export const statusKeys = {
  all: queryRoots.status,
  summary: () => [...queryRoots.status, 'summary'] as const,
  events: (params: StatusEventListParams) => [...queryRoots.status, 'events', params] as const,
}

/** `GET /status/summary`. */
export function useStatusSummary() {
  return useQuery({
    queryKey: statusKeys.summary(),
    queryFn: ({ signal }) => api.get<StatusSummary>('/status/summary', { signal }),
    refetchInterval: 60_000,
  })
}

/** `GET /status/events` (newest first). */
export function useStatusEvents(
  params: StatusEventListParams,
  options: { enabled?: boolean } = {},
) {
  return useQuery({
    queryKey: statusKeys.events(params),
    queryFn: ({ signal }) => api.get<List<StatusEvent>>('/status/events', { params, signal }),
    placeholderData: keepPreviousData,
    enabled: options.enabled ?? true,
  })
}
