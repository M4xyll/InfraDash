import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from '@tanstack/react-query'

import { api } from '@/api/client'
import { hasCode } from '@/api/errors'
import { queryRoots } from '@/api/queryKeys'
import type {
  EnergyDaily,
  EnergyDailyParams,
  EnergyHistory,
  EnergyPDU,
  EnergyPDUInput,
  EnergySource,
  EnergySourceInput,
  EnergySummary,
  EnergyTariff,
  EnergyTariffInput,
  EnergyTestResult,
  Items,
  TimeRange,
} from '@/api/types'

/** Query keys of the energy module, all under the `energy` root. */
export const energyKeys = {
  all: queryRoots.energy,
  summary: () => [...queryRoots.energy, 'summary'] as const,
  daily: (params: EnergyDailyParams) => [...queryRoots.energy, 'daily', params] as const,
  history: (assetId: string, range: TimeRange) =>
    [...queryRoots.energy, 'history', assetId, range] as const,
  source: (assetId: string) => [...queryRoots.energy, 'source', assetId] as const,
  pdus: () => [...queryRoots.energy, 'pdus'] as const,
  tariffs: () => [...queryRoots.energy, 'tariffs'] as const,
}

/**
 * The summary is refreshed every 30 s: live watts are patched in between
 * from `energy.reading` events (see lib/liveReadings), so polling faster
 * would only re-run the server's report queries.
 */
export const SUMMARY_REFRESH_MS = 30_000

/**
 * Any change can move reports (a tariff re-prices history, a source changes
 * the forecast, a PDU feeds sources): refresh the whole module.
 */
function invalidateEnergy(queryClient: QueryClient): void {
  void queryClient.invalidateQueries({ queryKey: queryRoots.energy })
}

/** `GET /energy/summary`. */
export function useEnergySummary() {
  return useQuery({
    queryKey: energyKeys.summary(),
    queryFn: ({ signal }) => api.get<EnergySummary>('/energy/summary', { signal }),
    refetchInterval: SUMMARY_REFRESH_MS,
  })
}

/** `GET /energy/daily` for a month, of every server or of one. */
export function useEnergyDaily(params: EnergyDailyParams) {
  return useQuery({
    queryKey: energyKeys.daily(params),
    queryFn: ({ signal }) => api.get<EnergyDaily>('/energy/daily', { params, signal }),
    placeholderData: keepPreviousData,
    // Hourly energy grows by the hour: a few minutes of staleness is invisible.
    refetchInterval: 5 * 60_000,
  })
}

/** `GET /energy/servers/{id}/history`: short ranges come from raw readings and move faster. */
export function useEnergyHistory(assetId: string, range: TimeRange) {
  return useQuery({
    queryKey: energyKeys.history(assetId, range),
    queryFn: ({ signal }) =>
      api.get<EnergyHistory>(`/energy/servers/${assetId}/history`, { params: { range }, signal }),
    placeholderData: keepPreviousData,
    refetchInterval: range === '1h' || range === '6h' ? 60_000 : 5 * 60_000,
  })
}

/**
 * `GET /energy/servers/{id}`; `null` when the server has no source (404
 * `not_found`). Other errors, `module_disabled` included, stay errors.
 */
export function useEnergySource(assetId: string, options: { enabled?: boolean } = {}) {
  return useQuery({
    queryKey: energyKeys.source(assetId),
    queryFn: async ({ signal }) => {
      try {
        return await api.get<EnergySource>(`/energy/servers/${assetId}`, { signal })
      } catch (error) {
        if (hasCode(error, 'not_found')) return null
        throw error
      }
    },
    enabled: options.enabled ?? true,
    // Status changes (pending → ok/error) come from the poller, not this client.
    refetchInterval: SUMMARY_REFRESH_MS,
  })
}

/** `GET /energy/pdus` (by name). */
export function useEnergyPdus(options: { enabled?: boolean } = {}) {
  return useQuery({
    queryKey: energyKeys.pdus(),
    queryFn: ({ signal }) => api.get<Items<EnergyPDU>>('/energy/pdus', { signal }),
    select: (data) => data.items,
    enabled: options.enabled ?? true,
  })
}

/** `GET /energy/tariffs` (default tariffs first, then by location, newest first). */
export function useEnergyTariffs() {
  return useQuery({
    queryKey: energyKeys.tariffs(),
    queryFn: ({ signal }) => api.get<Items<EnergyTariff>>('/energy/tariffs', { signal }),
    select: (data) => data.items,
  })
}

/** `PUT /energy/servers/{id}` (full replace). Errors are shown inside the form. */
export function useSaveSource(assetId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: EnergySourceInput) =>
      api.put<EnergySource>(`/energy/servers/${assetId}`, body),
    meta: { errorToast: false },
    onSuccess: (saved) => {
      queryClient.setQueryData(energyKeys.source(assetId), saved)
      invalidateEnergy(queryClient)
    },
  })
}

/** `DELETE /energy/servers/{id}`: polling stops, measured energy is kept. */
export function useDeleteSource(assetId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: () => api.delete<void>(`/energy/servers/${assetId}`),
    onSuccess: () => {
      queryClient.setQueryData(energyKeys.source(assetId), null)
      invalidateEnergy(queryClient)
    },
  })
}

/** `POST /energy/servers/{id}/test`: failures are `ok: false`; 429 shown inline. */
export function useTestSource(assetId: string) {
  return useMutation({
    mutationFn: () => api.post<EnergyTestResult>(`/energy/servers/${assetId}/test`),
    meta: { errorToast: false },
  })
}

/** `POST /energy/pdus`. Errors are shown inside the form. */
export function useCreatePdu() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: EnergyPDUInput) => api.post<EnergyPDU>('/energy/pdus', body),
    meta: { errorToast: false },
    onSuccess: () => invalidateEnergy(queryClient),
  })
}

/** `PATCH /energy/pdus/{id}`. Errors are shown inside the form. */
export function useUpdatePdu() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: EnergyPDUInput }) =>
      api.patch<EnergyPDU>(`/energy/pdus/${id}`, body),
    meta: { errorToast: false },
    onSuccess: () => invalidateEnergy(queryClient),
  })
}

/** `DELETE /energy/pdus/{id}` (409 while outlets are mapped: shown in the dialog). */
export function useDeletePdu() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.delete<void>(`/energy/pdus/${id}`),
    meta: { errorToast: false },
    onSuccess: () => invalidateEnergy(queryClient),
  })
}

/** `POST /energy/pdus/{id}/test`: reads one outlet once. */
export function useTestPdu() {
  return useMutation({
    mutationFn: ({ id, outlet }: { id: string; outlet: number }) =>
      api.post<EnergyTestResult>(`/energy/pdus/${id}/test`, { outlet }),
    meta: { errorToast: false },
  })
}

/** `POST /energy/tariffs`. Errors are shown inside the form. */
export function useCreateTariff() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: EnergyTariffInput) => api.post<EnergyTariff>('/energy/tariffs', body),
    meta: { errorToast: false },
    onSuccess: () => invalidateEnergy(queryClient),
  })
}

/** `PATCH /energy/tariffs/{id}`. Errors are shown inside the form. */
export function useUpdateTariff() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: EnergyTariffInput }) =>
      api.patch<EnergyTariff>(`/energy/tariffs/${id}`, body),
    meta: { errorToast: false },
    onSuccess: () => invalidateEnergy(queryClient),
  })
}

/** `DELETE /energy/tariffs/{id}`. */
export function useDeleteTariff() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.delete<void>(`/energy/tariffs/${id}`),
    onSuccess: () => invalidateEnergy(queryClient),
  })
}
