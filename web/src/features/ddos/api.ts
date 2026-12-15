import { keepPreviousData, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'

import { api } from '@/api/client'
import { queryRoots } from '@/api/queryKeys'
import type {
  DDoSEvent,
  DDoSEventListParams,
  DDoSSummary,
  List,
  ProtectedIP,
  ProtectedIPListParams,
} from '@/api/types'

/**
 * Query keys of the anti-DDoS views, under the `ddos` root: the realtime
 * `ddos` topic refreshes them whenever a provider reports an event.
 */
export const ddosKeys = {
  all: queryRoots.ddos,
  summary: () => [...queryRoots.ddos, 'summary'] as const,
  events: (params: DDoSEventListParams) => [...queryRoots.ddos, 'events', params] as const,
  event: (id: string) => [...queryRoots.ddos, 'event', id] as const,
  ips: (params: ProtectedIPListParams) => [...queryRoots.ddos, 'ips', params] as const,
}

/** `GET /ddos/summary`. */
export function useDdosSummary() {
  return useQuery({
    queryKey: ddosKeys.summary(),
    queryFn: ({ signal }) => api.get<DDoSSummary>('/ddos/summary', { signal }),
    refetchInterval: 60_000,
  })
}

/** `GET /ddos/events` (newest first). */
export function useDdosEvents(params: DDoSEventListParams, options: { enabled?: boolean } = {}) {
  return useQuery({
    queryKey: ddosKeys.events(params),
    queryFn: ({ signal }) => api.get<List<DDoSEvent>>('/ddos/events', { params, signal }),
    placeholderData: keepPreviousData,
    enabled: options.enabled ?? true,
  })
}

/**
 * `GET /ddos/events/{id}`. Seeded from any cached list containing the event
 * so the detail sheet opens instantly.
 */
export function useDdosEvent(id: string | null) {
  const queryClient = useQueryClient()
  const cached = id ? findCachedEvent(queryClient, id) : undefined
  return useQuery({
    queryKey: ddosKeys.event(id ?? ''),
    queryFn: ({ signal }) => api.get<DDoSEvent>(`/ddos/events/${id ?? ''}`, { signal }),
    enabled: Boolean(id),
    placeholderData: cached,
  })
}

/** An event already loaded by one of the event lists, if any. */
function findCachedEvent(queryClient: QueryClient, id: string): DDoSEvent | undefined {
  for (const [, list] of queryClient.getQueriesData<List<DDoSEvent>>({
    queryKey: [...queryRoots.ddos, 'events'],
  })) {
    const hit = list?.items.find((e) => e.id === id)
    if (hit) return hit
  }
  return undefined
}

/** `GET /ddos/ips`. */
export function useProtectedIps(params: ProtectedIPListParams) {
  return useQuery({
    queryKey: ddosKeys.ips(params),
    queryFn: ({ signal }) => api.get<List<ProtectedIP>>('/ddos/ips', { params, signal }),
    placeholderData: keepPreviousData,
  })
}
