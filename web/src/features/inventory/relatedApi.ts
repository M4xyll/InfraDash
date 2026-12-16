import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { api } from '@/api/client'
import { queryRoots } from '@/api/queryKeys'
import type {
  AllocateAddressRequest,
  AssetSmartSnapshot,
  AssetSmartTest,
  BackupJob,
  BandwidthHistory,
  CreateEnrollmentTokenRequest,
  CreateEnrollmentTokenResponse,
  CreateMonitorRequest,
  IPAddress,
  List,
  MaintenanceWindow,
  MaintenanceWindowRequest,
  MetricSeries,
  Monitor,
  SmartTestRequest,
  StatusEvent,
  StorageAllocation,
  StoragePool,
  Subnet,
  TimeRange,
} from '@/api/types'

import { assetKeys } from './api'

/**
 * Data owned by other modules, filtered by asset (docs/api.md §3, "The asset
 * detail page composes data..."). Keys live under each module's root so the
 * owning feature's mutations and realtime events refresh them too.
 */
export const relatedKeys = {
  addresses: (assetId: string) => [...queryRoots.ipam, 'by-asset', assetId] as const,
  subnetPicker: (q: string) => [...queryRoots.ipam, 'subnet-picker', { q }] as const,
  monitors: (assetId: string) => [...queryRoots.monitors, 'by-asset', assetId] as const,
  maintenanceWindows: (assetId: string) =>
    [...queryRoots.monitors, 'maintenance-windows', assetId] as const,
  statusEvents: (assetId: string) => [...queryRoots.status, 'events-by-asset', assetId] as const,
  pools: (assetId: string) => [...queryRoots.storage, 'pools-by-asset', assetId] as const,
  allocations: (assetId: string) =>
    [...queryRoots.storage, 'allocations-by-asset', assetId] as const,
  backupJobs: (assetId: string) => [...queryRoots.backups, 'jobs-by-asset', assetId] as const,
  metrics: (assetId: string, range: TimeRange) =>
    [...queryRoots.metrics, 'asset', assetId, range] as const,
  bandwidth: (assetId: string, range: TimeRange) =>
    [...queryRoots.bandwidth, 'history', { asset_id: assetId, range }] as const,
  smart: (assetId: string) => [...queryRoots.assets, 'smart', assetId] as const,
}

interface Gate {
  /** The caller holds the read permission of the owning module. */
  enabled: boolean
}

/** `GET /ipam/addresses?asset_id=` [ipam:read]. */
export function useAssetAddresses(assetId: string, { enabled }: Gate) {
  return useQuery({
    queryKey: relatedKeys.addresses(assetId),
    queryFn: ({ signal }) =>
      api.get<List<IPAddress>>('/ipam/addresses', {
        params: { asset_id: assetId, limit: 200 },
        signal,
      }),
    enabled,
  })
}

/** `GET /ipam/subnets?q=` for the "allocate IP" subnet picker [ipam:read]. */
export function useSubnetOptions(q: string, { enabled }: Gate) {
  return useQuery({
    queryKey: relatedKeys.subnetPicker(q),
    queryFn: ({ signal }) =>
      api.get<List<Subnet>>('/ipam/subnets', { params: { q, limit: 50 }, signal }),
    placeholderData: keepPreviousData,
    staleTime: 30_000,
    enabled,
  })
}

/** `POST /ipam/subnets/{id}/allocate` [ipam:write]: next free address. */
export function useAllocateAddress(assetId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ subnetId, body }: { subnetId: string; body: AllocateAddressRequest }) =>
      api.post<IPAddress>(`/ipam/subnets/${subnetId}/allocate`, body),
    meta: { errorToast: false },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: queryRoots.ipam })
      // primary_ip of the asset may change.
      void queryClient.invalidateQueries({ queryKey: assetKeys.detail(assetId) })
      void queryClient.invalidateQueries({ queryKey: assetKeys.lists() })
    },
  })
}

/** `GET /monitors?asset_id=` [monitoring:read]. */
export function useAssetMonitors(assetId: string, { enabled }: Gate) {
  return useQuery({
    queryKey: relatedKeys.monitors(assetId),
    queryFn: ({ signal }) =>
      api.get<List<Monitor>>('/monitors', { params: { asset_id: assetId, limit: 100 }, signal }),
    enabled,
  })
}

/** `POST /monitors` [monitoring:write]. Errors are shown inside the form. */
export function useCreateMonitor() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: CreateMonitorRequest) => api.post<Monitor>('/monitors', body),
    meta: { errorToast: false },
    onSuccess: () => {
      for (const root of [queryRoots.monitors, queryRoots.status, queryRoots.assets]) {
        void queryClient.invalidateQueries({ queryKey: root })
      }
    },
  })
}

/** `GET /maintenance-windows?asset_id=` [monitoring:read]. */
export function useAssetMaintenanceWindows(assetId: string, { enabled }: Gate) {
  return useQuery({
    queryKey: relatedKeys.maintenanceWindows(assetId),
    queryFn: ({ signal }) =>
      api.get<List<MaintenanceWindow>>('/maintenance-windows', {
        params: { asset_id: assetId },
        signal,
      }),
    enabled,
  })
}

/** `POST /maintenance-windows` [monitoring:write]. Errors go to the form. */
export function useCreateMaintenanceWindow(assetId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: MaintenanceWindowRequest) =>
      api.post<MaintenanceWindow>('/maintenance-windows', body),
    meta: { errorToast: false },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: relatedKeys.maintenanceWindows(assetId) })
      void queryClient.invalidateQueries({ queryKey: queryRoots.status })
      void queryClient.invalidateQueries({ queryKey: queryRoots.assets })
    },
  })
}

/** `PATCH /maintenance-windows/{id}` [monitoring:write] (enable, edit). */
export function useUpdateMaintenanceWindow(assetId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: MaintenanceWindowRequest }) =>
      api.patch<MaintenanceWindow>(`/maintenance-windows/${id}`, body),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: relatedKeys.maintenanceWindows(assetId) })
      void queryClient.invalidateQueries({ queryKey: queryRoots.status })
      void queryClient.invalidateQueries({ queryKey: queryRoots.assets })
    },
  })
}

/** `DELETE /maintenance-windows/{id}` [monitoring:write]. */
export function useDeleteMaintenanceWindow(assetId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.delete<void>(`/maintenance-windows/${id}`),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: relatedKeys.maintenanceWindows(assetId) })
      void queryClient.invalidateQueries({ queryKey: queryRoots.status })
      void queryClient.invalidateQueries({ queryKey: queryRoots.assets })
    },
  })
}

/** `GET /status/events?asset_id=` (latest first) [monitoring:read]. */ export function useAssetStatusEvents(
  assetId: string,
  { enabled }: Gate,
) {
  return useQuery({
    queryKey: relatedKeys.statusEvents(assetId),
    queryFn: ({ signal }) =>
      api.get<List<StatusEvent>>('/status/events', {
        params: { asset_id: assetId, limit: 25 },
        signal,
      }),
    enabled,
  })
}

/** `GET /storage/pools?asset_id=` [storage:read]. */
export function useAssetPools(assetId: string, { enabled }: Gate) {
  return useQuery({
    queryKey: relatedKeys.pools(assetId),
    queryFn: ({ signal }) =>
      api.get<List<StoragePool>>('/storage/pools', {
        params: { asset_id: assetId, limit: 100 },
        signal,
      }),
    enabled,
  })
}

/** `GET /storage/allocations?asset_id=` [storage:read]. */
export function useAssetAllocations(assetId: string, { enabled }: Gate) {
  return useQuery({
    queryKey: relatedKeys.allocations(assetId),
    queryFn: ({ signal }) =>
      api.get<List<StorageAllocation>>('/storage/allocations', {
        params: { asset_id: assetId, limit: 200 },
        signal,
      }),
    enabled,
  })
}

/** `GET /backups/jobs?asset_id=` [storage:read]. */
export function useAssetBackupJobs(assetId: string, { enabled }: Gate) {
  return useQuery({
    queryKey: relatedKeys.backupJobs(assetId),
    queryFn: ({ signal }) =>
      api.get<List<BackupJob>>('/backups/jobs', {
        params: { asset_id: assetId, limit: 100 },
        signal,
      }),
    enabled,
  })
}

/** `GET /assets/{id}/smart` [assets:read]: SMART disks + test history. */
export function useAssetSmart(assetId: string, { enabled }: Gate) {
  return useQuery({
    queryKey: relatedKeys.smart(assetId),
    queryFn: ({ signal }) => api.get<AssetSmartSnapshot>(`/assets/${assetId}/smart`, { signal }),
    enabled,
  })
}

/**
 * `POST /assets/{id}/smart-tests` [assets:write]: queue a self-test the
 * agent starts on its next report. Errors are shown inside the form/dialog.
 */
export function useRequestSmartTest(assetId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: SmartTestRequest) =>
      api.post<AssetSmartTest>(`/assets/${assetId}/smart-tests`, body),
    meta: { errorToast: false },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: relatedKeys.smart(assetId) })
    },
  })
}

/** `GET /metrics/assets/{id}?range=` [metrics:read]. */
export function useAssetMetrics(assetId: string, range: TimeRange, { enabled }: Gate) {
  return useQuery({
    queryKey: relatedKeys.metrics(assetId, range),
    queryFn: ({ signal }) =>
      api.get<MetricSeries>(`/metrics/assets/${assetId}`, { params: { range }, signal }),
    placeholderData: keepPreviousData,
    enabled,
  })
}

/** `GET /bandwidth/history?asset_id=&range=` (with p95) [metrics:read]. */
export function useAssetBandwidth(assetId: string, range: TimeRange, { enabled }: Gate) {
  return useQuery({
    queryKey: relatedKeys.bandwidth(assetId, range),
    queryFn: ({ signal }) =>
      api.get<BandwidthHistory>('/bandwidth/history', {
        params: { asset_id: assetId, range },
        signal,
      }),
    placeholderData: keepPreviousData,
    enabled,
  })
}

/**
 * `POST /agents/enrollment-tokens` bound to an asset [agents:write]. The
 * response holds a one-time secret: it is only kept in component state and
 * dropped (`reset()`) when the dialog closes.
 */
export function useCreateEnrollmentToken() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: CreateEnrollmentTokenRequest) =>
      api.post<CreateEnrollmentTokenResponse>('/agents/enrollment-tokens', body),
    // Never keep the secret in the mutation cache longer than needed.
    gcTime: 0,
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: queryRoots.agents }),
  })
}
