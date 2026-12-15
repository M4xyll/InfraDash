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
  Agent,
  AgentListParams,
  CreateEnrollmentTokenRequest,
  CreateEnrollmentTokenResponse,
  EnrollmentToken,
  InstallInfo,
  Items,
  List,
  Settings,
  UpdateAgentRequest,
} from '@/api/types'
import { useRealtimeTypedEvent } from '@/lib/realtime'

/** Query keys of the agents feature (root `agents`). */
export const agentKeys = {
  all: queryRoots.agents,
  lists: () => [...queryRoots.agents, 'list'] as const,
  list: (params: AgentListParams) => [...queryRoots.agents, 'list', params] as const,
  tokens: (includeInactive: boolean) =>
    [...queryRoots.agents, 'enrollment-tokens', { include_inactive: includeInactive }] as const,
  installInfo: () => [...queryRoots.agents, 'install-info'] as const,
}

/** Instance settings (for `instance.public_url`), under the `settings` root. */
export const instanceSettingsKey = [...queryRoots.settings, 'all'] as const

/** Agents change assets (status, agent badge), the dashboard and the status page. */
function invalidateAgents(queryClient: QueryClient): void {
  for (const root of [
    queryRoots.agents,
    queryRoots.assets,
    queryRoots.overview,
    queryRoots.status,
  ]) {
    void queryClient.invalidateQueries({ queryKey: root })
  }
}

/** `GET /agents` (filters and pagination on the server). */
export function useAgents(params: AgentListParams) {
  return useQuery({
    queryKey: agentKeys.list(params),
    queryFn: ({ signal }) => api.get<List<Agent>>('/agents', { params: { ...params }, signal }),
    placeholderData: keepPreviousData,
  })
}

/** `PATCH /agents/{id}` from the edit sheet (422 shown in the form). */
export function useUpdateAgent() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdateAgentRequest }) =>
      api.patch<Agent>(`/agents/${id}`, body),
    meta: { errorToast: false },
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: agentKeys.all }),
  })
}

/** `POST /agents/{id}/revoke`: the agent's credentials stop working at once. */
export function useRevokeAgent() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.post<Agent>(`/agents/${id}/revoke`),
    onSuccess: () => invalidateAgents(queryClient),
  })
}

/** `DELETE /agents/{id}` (the asset is kept). */
export function useDeleteAgent() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.delete<void>(`/agents/${id}`),
    onSuccess: () => invalidateAgents(queryClient),
  })
}

/**
 * `GET /agents/enrollment-tokens`. The wizard polls it (every 3 s) to see the
 * token's `use_count` grow when the new agent enrols.
 */
export function useEnrollmentTokens(
  includeInactive: boolean,
  options: { refetchInterval?: number | false; enabled?: boolean } = {},
) {
  return useQuery({
    queryKey: agentKeys.tokens(includeInactive),
    queryFn: ({ signal }) =>
      api.get<Items<EnrollmentToken>>('/agents/enrollment-tokens', {
        params: { include_inactive: includeInactive || undefined },
        signal,
      }),
    select: (data) => data.items,
    refetchInterval: options.refetchInterval ?? false,
    enabled: options.enabled ?? true,
  })
}

/** `POST /agents/enrollment-tokens`: the response holds the one-time secret. */
export function useCreateEnrollmentToken() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: CreateEnrollmentTokenRequest) =>
      api.post<CreateEnrollmentTokenResponse>('/agents/enrollment-tokens', body),
    meta: { errorToast: false },
    onSuccess: () =>
      void queryClient.invalidateQueries({ queryKey: [...queryRoots.agents, 'enrollment-tokens'] }),
  })
}

/** `DELETE /agents/enrollment-tokens/{id}` (revocation). */
export function useRevokeEnrollmentToken() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.delete<void>(`/agents/enrollment-tokens/${id}`),
    onSuccess: () =>
      void queryClient.invalidateQueries({ queryKey: [...queryRoots.agents, 'enrollment-tokens'] }),
  })
}

/** `GET /agents/install-info`: version and checksums of the published binaries. */
export function useInstallInfo(enabled = true) {
  return useQuery({
    queryKey: agentKeys.installInfo(),
    queryFn: ({ signal }) => api.get<InstallInfo>('/agents/install-info', { signal }),
    staleTime: 5 * 60_000,
    enabled,
  })
}

/** `GET /settings` (needs settings:read): tells whether the public URL is configured. */
export function useInstanceSettings(enabled: boolean) {
  return useQuery({
    queryKey: instanceSettingsKey,
    queryFn: ({ signal }) => api.get<Settings>('/settings', { signal }),
    staleTime: 60_000,
    enabled,
  })
}

/**
 * Keeps agent lists live: `agent.connection_changed` (status topic) flips
 * the online flag in every cached list at once, without waiting for the
 * refetch of the `agents` root that the global realtime table schedules.
 */
export function useAgentsRealtime(): void {
  const queryClient = useQueryClient()
  useRealtimeTypedEvent('agent.connection_changed', 'status', (data, message) => {
    queryClient.setQueriesData<List<Agent>>({ queryKey: agentKeys.lists() }, (list) =>
      list
        ? {
            ...list,
            items: list.items.map((a) =>
              a.id === data.agent_id
                ? {
                    ...a,
                    online: data.online,
                    last_seen_at: data.online ? message.at : a.last_seen_at,
                  }
                : a,
            ),
          }
        : list,
    )
  })
}
