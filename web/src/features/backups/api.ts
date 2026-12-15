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
  AssetDetail,
  BackupJob,
  BackupJobListParams,
  BackupTarget,
  CreateBackupJobRequest,
  CreateBackupTargetRequest,
  List,
  UpdateBackupJobRequest,
  UpdateBackupTargetRequest,
} from '@/api/types'

/** Targets are few (one per backup server/bucket): the page loads them all at once. */
const TARGET_LIMIT = 500

/** Query keys of the backups feature, all under the `backups` root. */
export const backupKeys = {
  all: queryRoots.backups,
  targets: () => [...queryRoots.backups, 'targets'] as const,
  targetList: () => [...queryRoots.backups, 'targets', 'list', { limit: TARGET_LIMIT }] as const,
  jobs: () => [...queryRoots.backups, 'jobs'] as const,
  jobList: (params: BackupJobListParams) =>
    [...queryRoots.backups, 'jobs', 'list', params] as const,
}

/** Same key as the shared AssetPicker lookup, so both share one cached AssetDetail. */
const assetDetailKey = (id: string) => [...queryRoots.assets, 'detail', id] as const

/**
 * Job changes move the target counters (jobs, failed) and target changes
 * feed the storage page's backup card and the dashboard: refresh all three.
 */
function invalidateBackups(queryClient: QueryClient): void {
  void queryClient.invalidateQueries({ queryKey: queryRoots.backups })
  void queryClient.invalidateQueries({ queryKey: queryRoots.storage })
  void queryClient.invalidateQueries({ queryKey: queryRoots.overview })
}

/** Every backup target (`GET /backups/targets`). */
export function useBackupTargets() {
  return useQuery({
    queryKey: backupKeys.targetList(),
    queryFn: ({ signal }) =>
      api.get<List<BackupTarget>>('/backups/targets', {
        params: { limit: TARGET_LIMIT },
        signal,
      }),
  })
}

/** `GET /backups/jobs`. */
export function useBackupJobs(params: BackupJobListParams) {
  return useQuery({
    queryKey: backupKeys.jobList(params),
    queryFn: ({ signal }) => api.get<List<BackupJob>>('/backups/jobs', { params, signal }),
    placeholderData: keepPreviousData,
  })
}

/** `GET /assets/{id}`: the filesystems an agent reports, for the mountpoint picker. */
export function useAssetFilesystems(assetId: string | null) {
  return useQuery({
    queryKey: assetDetailKey(assetId ?? ''),
    queryFn: ({ signal }) => api.get<AssetDetail>(`/assets/${assetId ?? ''}`, { signal }),
    enabled: Boolean(assetId),
    staleTime: 60_000,
    select: (asset) => ({ agent: asset.agent, filesystems: asset.filesystems }),
  })
}

/** `POST /backups/targets`. Errors are shown inside the form. */
export function useCreateTarget() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: CreateBackupTargetRequest) =>
      api.post<BackupTarget>('/backups/targets', body),
    meta: { errorToast: false },
    onSuccess: () => invalidateBackups(queryClient),
  })
}

/** `PATCH /backups/targets/{id}`. Errors are shown inside the form. */
export function useUpdateTarget() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdateBackupTargetRequest }) =>
      api.patch<BackupTarget>(`/backups/targets/${id}`, body),
    meta: { errorToast: false },
    onSuccess: () => invalidateBackups(queryClient),
  })
}

/** `DELETE /backups/targets/{id}` (its jobs are deleted with it). */
export function useDeleteTarget() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.delete<void>(`/backups/targets/${id}`),
    onSuccess: () => invalidateBackups(queryClient),
  })
}

/** `POST /backups/jobs`. Errors are shown inside the form. */
export function useCreateJob() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: CreateBackupJobRequest) => api.post<BackupJob>('/backups/jobs', body),
    meta: { errorToast: false },
    onSuccess: () => invalidateBackups(queryClient),
  })
}

/** `PATCH /backups/jobs/{id}`. Errors are shown inside the form. */
export function useUpdateJob() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdateBackupJobRequest }) =>
      api.patch<BackupJob>(`/backups/jobs/${id}`, body),
    meta: { errorToast: false },
    onSuccess: () => invalidateBackups(queryClient),
  })
}

type JobListSnapshot = [readonly unknown[], List<BackupJob> | undefined][]

/** Applies `change` to every cached job list and returns the previous data. */
async function patchJobLists(
  queryClient: QueryClient,
  change: (items: BackupJob[]) => { items: BackupJob[]; removed: number },
): Promise<JobListSnapshot> {
  await queryClient.cancelQueries({ queryKey: backupKeys.jobs() })
  const snapshot: JobListSnapshot = queryClient.getQueriesData<List<BackupJob>>({
    queryKey: backupKeys.jobs(),
  })
  queryClient.setQueriesData<List<BackupJob>>({ queryKey: backupKeys.jobs() }, (old) => {
    if (!old) return old
    const { items, removed } = change(old.items)
    return { ...old, items, total: Math.max(0, old.total - removed) }
  })
  return snapshot
}

function restore(queryClient: QueryClient, snapshot: JobListSnapshot | undefined): void {
  snapshot?.forEach(([key, data]) => queryClient.setQueryData(key, data))
}

/** Pauses or resumes a job; the row flips at once and reverts on failure. */
export function useToggleJob() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, enabled }: { id: string; enabled: boolean }) =>
      api.patch<BackupJob>(`/backups/jobs/${id}`, { enabled }),
    onMutate: async ({ id, enabled }) => ({
      snapshot: await patchJobLists(queryClient, (items) => ({
        items: items.map((j) => (j.id === id ? { ...j, enabled } : j)),
        removed: 0,
      })),
    }),
    onError: (_error, _vars, context) => restore(queryClient, context?.snapshot),
    onSettled: () => invalidateBackups(queryClient),
  })
}

/** `DELETE /backups/jobs/{id}`: optimistic removal from the lists. */
export function useDeleteJob() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.delete<void>(`/backups/jobs/${id}`),
    onMutate: async (id) => ({
      snapshot: await patchJobLists(queryClient, (items) => {
        const next = items.filter((j) => j.id !== id)
        return { items: next, removed: items.length - next.length }
      }),
    }),
    onError: (_error, _id, context) => restore(queryClient, context?.snapshot),
    onSettled: () => invalidateBackups(queryClient),
  })
}
