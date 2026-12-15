import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'

import { api } from '@/api/client'
import { queryRoots } from '@/api/queryKeys'
import type {
  CreateIntegrationRequest,
  Integration,
  IntegrationType,
  Items,
  OkMessage,
  UpdateIntegrationRequest,
} from '@/api/types'

/** Query keys of the integrations feature (root `integrations`). */
export const integrationKeys = {
  all: queryRoots.integrations,
  types: () => [...queryRoots.integrations, 'types'] as const,
  list: () => [...queryRoots.integrations, 'list'] as const,
}

/**
 * Integrations feed the anti-DDoS page (providers, events) and Proxmox sync
 * feeds the inventory: refresh those roots too after a change.
 */
function invalidateIntegrations(queryClient: QueryClient): void {
  for (const root of [queryRoots.integrations, queryRoots.ddos]) {
    void queryClient.invalidateQueries({ queryKey: root })
  }
}

/** `GET /integrations/types`: the catalogue rarely changes during a session. */
export function useIntegrationTypes() {
  return useQuery({
    queryKey: integrationKeys.types(),
    queryFn: ({ signal }) => api.get<Items<IntegrationType>>('/integrations/types', { signal }),
    select: (data) => data.items,
    staleTime: 5 * 60_000,
  })
}

/**
 * `GET /integrations`. Syncs run in the background on the server and no
 * realtime topic covers them, so the list refreshes itself every 30 s.
 */
export function useIntegrations() {
  return useQuery({
    queryKey: integrationKeys.list(),
    queryFn: ({ signal }) => api.get<Items<Integration>>('/integrations', { signal }),
    select: (data) => data.items,
    refetchInterval: 30_000,
  })
}

/** `POST /integrations`. The form shows 422 errors inline. */
export function useCreateIntegration() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: CreateIntegrationRequest) => api.post<Integration>('/integrations', body),
    meta: { errorToast: false },
    onSuccess: (created) => {
      // Insert at once: webhook types reopen the sheet on the new row to show its URL.
      queryClient.setQueryData<Items<Integration>>(integrationKeys.list(), (data) =>
        data ? { items: [...data.items, created] } : data,
      )
      invalidateIntegrations(queryClient)
    },
  })
}

/** `PATCH /integrations/{id}` from the edit form (inline errors). */
export function useUpdateIntegration() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdateIntegrationRequest }) =>
      api.patch<Integration>(`/integrations/${id}`, body),
    meta: { errorToast: false },
    onSuccess: () => invalidateIntegrations(queryClient),
  })
}

/**
 * Enabled switch of the list: optimistic, so the switch moves at once and
 * rolls back when the server refuses.
 */
export function useToggleIntegration() {
  const queryClient = useQueryClient()
  const key = integrationKeys.list()
  return useMutation({
    mutationFn: ({ id, enabled }: { id: string; enabled: boolean }) =>
      api.patch<Integration>(`/integrations/${id}`, { enabled }),
    onMutate: async ({ id, enabled }) => {
      await queryClient.cancelQueries({ queryKey: key })
      const previous = queryClient.getQueryData<Items<Integration>>(key)
      queryClient.setQueryData<Items<Integration>>(key, (data) =>
        data ? { items: data.items.map((i) => (i.id === id ? { ...i, enabled } : i)) } : data,
      )
      return { previous }
    },
    onError: (_error, _vars, context) => {
      if (context?.previous) queryClient.setQueryData(key, context.previous)
    },
    onSettled: () => invalidateIntegrations(queryClient),
  })
}

/** `DELETE /integrations/{id}`. */
export function useDeleteIntegration() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.delete<void>(`/integrations/${id}`),
    onSuccess: () => invalidateIntegrations(queryClient),
  })
}

/** `POST /integrations/{id}/test`: checks the saved configuration (errors shown inline). */
export function useTestIntegration() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.post<OkMessage>(`/integrations/${id}/test`),
    meta: { errorToast: false },
    onSettled: () => void queryClient.invalidateQueries({ queryKey: integrationKeys.list() }),
  })
}

/** `POST /integrations/{id}/sync`: runs one synchronisation now (errors shown inline). */
export function useSyncIntegration() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.post<OkMessage>(`/integrations/${id}/sync`),
    meta: { errorToast: false },
    onSettled: () => {
      invalidateIntegrations(queryClient)
      // A Proxmox sync creates and updates VMs.
      void queryClient.invalidateQueries({ queryKey: queryRoots.assets })
      void queryClient.invalidateQueries({ queryKey: queryRoots.topology })
    },
  })
}
