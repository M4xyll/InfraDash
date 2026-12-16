import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from '@tanstack/react-query'

import { api } from '@/api/client'
import { queryRoots } from '@/api/queryKeys'
import type {
  CreateMonitorRequest,
  List,
  Monitor,
  MonitorListParams,
  MonitorResult,
  MonitorResults,
  MonitorUptime,
  TimeRange,
  UpdateMonitorRequest,
} from '@/api/types'

/**
 * Query keys of monitors. Everything lives under the `monitors` root, which
 * the realtime `status` topic refreshes on every monitor transition.
 */
export const monitorKeys = {
  all: queryRoots.monitors,
  lists: () => [...queryRoots.monitors, 'list'] as const,
  list: (params: MonitorListParams) => [...queryRoots.monitors, 'list', params] as const,
  detail: (id: string) => [...queryRoots.monitors, 'detail', id] as const,
  results: (id: string, range: TimeRange) =>
    [...queryRoots.monitors, 'results', id, range] as const,
  uptime: (id: string) => [...queryRoots.monitors, 'uptime', id] as const,
}

/** Roots touched by a monitor mutation (monitor counts feed the overview). */
function invalidateMonitors(queryClient: QueryClient): void {
  for (const root of [queryRoots.monitors, queryRoots.status, queryRoots.overview]) {
    void queryClient.invalidateQueries({ queryKey: root })
  }
}

/** `GET /monitors` (server-side filters and pagination). */
export function useMonitorList(params: MonitorListParams, options: { enabled?: boolean } = {}) {
  return useQuery({
    queryKey: monitorKeys.list(params),
    queryFn: ({ signal }) => api.get<List<Monitor>>('/monitors', { params, signal }),
    placeholderData: keepPreviousData,
    enabled: options.enabled ?? true,
  })
}

/** `GET /monitors/{id}`. */
export function useMonitor(id: string | undefined) {
  return useQuery({
    queryKey: monitorKeys.detail(id ?? ''),
    queryFn: ({ signal }) => api.get<Monitor>(`/monitors/${id ?? ''}`, { signal }),
    enabled: Boolean(id),
  })
}

/**
 * `GET /monitors/{id}/results?range`. Refetched every minute: results have
 * no realtime event of their own, only status transitions do.
 */
export function useMonitorResults(id: string | undefined, range: TimeRange) {
  return useQuery({
    queryKey: monitorKeys.results(id ?? '', range),
    queryFn: ({ signal }) =>
      api.get<MonitorResults>(`/monitors/${id ?? ''}/results`, { params: { range }, signal }),
    enabled: Boolean(id),
    // No placeholder across ranges: old points bucketed with a new range would mislead.
    refetchInterval: 60_000,
  })
}

/** `GET /monitors/{id}/uptime?days`: per-day availability for the heatmap. */
export function useMonitorUptime(id: string | undefined, days = 90) {
  return useQuery({
    queryKey: monitorKeys.uptime(id ?? ''),
    queryFn: ({ signal }) =>
      api.get<MonitorUptime>(`/monitors/${id ?? ''}/uptime`, { params: { days }, signal }),
    enabled: Boolean(id),
    staleTime: 5 * 60_000,
  })
}

/** `POST /monitors`. Errors are shown inline by the form. */
export function useCreateMonitor() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: CreateMonitorRequest) => api.post<Monitor>('/monitors', body),
    meta: { errorToast: false },
    onSuccess: (monitor) => {
      queryClient.setQueryData(monitorKeys.detail(monitor.id), monitor)
      invalidateMonitors(queryClient)
    },
  })
}

/** `PATCH /monitors/{id}`. Errors are shown inline by the form. */
export function useUpdateMonitor() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdateMonitorRequest }) =>
      api.patch<Monitor>(`/monitors/${id}`, body),
    meta: { errorToast: false },
    onSuccess: (monitor) => {
      queryClient.setQueryData(monitorKeys.detail(monitor.id), monitor)
      invalidateMonitors(queryClient)
    },
  })
}

/** Applies `patch` to a monitor wherever it is cached (lists and detail). */
function patchCachedMonitor(
  queryClient: QueryClient,
  id: string,
  patch: (monitor: Monitor) => Monitor,
): void {
  queryClient.setQueriesData<List<Monitor>>({ queryKey: monitorKeys.lists() }, (list) =>
    list ? { ...list, items: list.items.map((m) => (m.id === id ? patch(m) : m)) } : list,
  )
  queryClient.setQueryData<Monitor>(monitorKeys.detail(id), (m) => (m ? patch(m) : m))
}

/**
 * Pause / resume a monitor from a switch. Optimistic: the switch flips at
 * once and rolls back if the server refuses.
 */
export function useToggleMonitor() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, enabled }: { id: string; enabled: boolean }) =>
      api.patch<Monitor>(`/monitors/${id}`, { enabled } satisfies UpdateMonitorRequest),
    onMutate: async ({ id, enabled }) => {
      await queryClient.cancelQueries({ queryKey: monitorKeys.all })
      const lists = queryClient.getQueriesData<List<Monitor>>({ queryKey: monitorKeys.lists() })
      const detail = queryClient.getQueryData<Monitor>(monitorKeys.detail(id))
      patchCachedMonitor(queryClient, id, (m) => ({ ...m, enabled }))
      return { lists, detail }
    },
    onError: (_error, { id }, context) => {
      context?.lists.forEach(([key, data]) => queryClient.setQueryData(key, data))
      if (context?.detail) queryClient.setQueryData(monitorKeys.detail(id), context.detail)
    },
    onSettled: () => invalidateMonitors(queryClient),
  })
}

/** `DELETE /monitors/{id}`. */
export function useDeleteMonitor() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.delete<void>(`/monitors/${id}`),
    onSuccess: (_data, id) => {
      queryClient.removeQueries({ queryKey: monitorKeys.detail(id) })
      invalidateMonitors(queryClient)
    },
  })
}

/**
 * `POST /monitors/{id}/check`: runs the check now (rate limited to one per
 * 5 s per monitor). The caller shows the result inline.
 */
export function useCheckMonitor(id: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: () => api.post<MonitorResult>(`/monitors/${id}/check`),
    // The result (including "rate limited") is shown next to the button.
    meta: { errorToast: false },
    onSuccess: (result) => {
      patchCachedMonitor(queryClient, id, (m) => ({
        ...m,
        last_checked_at: result.ts,
        last_latency_ms: result.ok ? result.latency_ms : m.last_latency_ms,
        last_error: result.error,
      }))
      void queryClient.invalidateQueries({ queryKey: monitorKeys.all })
    },
  })
}
