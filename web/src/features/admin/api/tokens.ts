import {
  useMutation,
  useQueries,
  useQuery,
  useQueryClient,
  type UseQueryResult,
} from '@tanstack/react-query'

import { api } from '@/api/client'
import type { ApiToken, CreateTokenRequest, CreateTokenResponse, Items, User } from '@/api/types'

import { auditKeys, tokenKeys } from './keys'

function fetchTokens(userId: string | null, signal: AbortSignal) {
  return api.get<Items<ApiToken>>('/tokens', {
    params: { user_id: userId ?? undefined },
    signal,
  })
}

/** `GET /tokens` of one user (`null` = the caller). */
export function useTokens(userId: string | null, enabled = true) {
  return useQuery({
    queryKey: tokenKeys.list(userId),
    queryFn: ({ signal }) => fetchTokens(userId, signal),
    select: (data) => data.items,
    enabled,
  })
}

/** Merged result of the per-user token queries. */
export interface AllTokensResult {
  tokens: ApiToken[] | undefined
  isPending: boolean
  isFetching: boolean
  error: Error | null
  refetch: () => void
}

type TokenQueryResult = UseQueryResult<Items<ApiToken>>

/** Stable `combine` of useAllTokens (TanStack memoises its output per input). */
function combineTokens(results: TokenQueryResult[]): AllTokensResult {
  const pending = results.some((r) => r.isPending)
  return {
    tokens: pending ? undefined : results.flatMap((r) => r.data?.items ?? []),
    isPending: pending,
    isFetching: results.some((r) => r.isFetching),
    error: results.find((r) => r.error)?.error ?? null,
    refetch: () => results.forEach((r) => void r.refetch()),
  }
}

const WAITING: AllTokensResult = {
  tokens: undefined,
  isPending: true,
  isFetching: true,
  error: null,
  refetch: () => undefined,
}

/**
 * Tokens of every user in `users`. The API lists tokens per user only, so
 * this fans out one request per account (instances have few users); the
 * results share the per-user cache entries with `useTokens`.
 */
export function useAllTokens(users: readonly User[] | undefined, enabled = true): AllTokensResult {
  const combined = useQueries({
    queries: (enabled ? (users ?? []) : []).map((u) => ({
      queryKey: tokenKeys.list(u.id),
      queryFn: ({ signal }: { signal: AbortSignal }) => fetchTokens(u.id, signal),
    })),
    combine: combineTokens,
  })
  return enabled && !users ? WAITING : combined
}

/** Mutation key of token creation (dialog footer pending state). */
export const tokenCreateMutationKey = [...tokenKeys.all, 'create'] as const

/** `POST /tokens` (session only). The secret is returned once: never cached. */
export function useCreateToken() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationKey: tokenCreateMutationKey,
    mutationFn: (body: CreateTokenRequest) => api.post<CreateTokenResponse>('/tokens', body),
    meta: { errorToast: false },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: tokenKeys.all })
      void queryClient.invalidateQueries({ queryKey: auditKeys.all })
    },
  })
}

/** `DELETE /tokens/{id}`: revocation. The row flips to "revoked" immediately. */
export function useRevokeToken() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (token: ApiToken) => api.delete<void>(`/tokens/${encodeURIComponent(token.id)}`),
    meta: { errorToast: false },
    onMutate: async (token) => {
      await queryClient.cancelQueries({ queryKey: tokenKeys.all })
      const revokedAt = new Date().toISOString()
      const snapshots = queryClient.getQueriesData<Items<ApiToken>>({ queryKey: tokenKeys.all })
      for (const [key, data] of snapshots) {
        if (!data) continue
        queryClient.setQueryData<Items<ApiToken>>(key, {
          items: data.items.map((t) => (t.id === token.id ? { ...t, revoked_at: revokedAt } : t)),
        })
      }
      return { snapshots }
    },
    onError: (_error, _token, context) => {
      context?.snapshots.forEach(([key, data]) => queryClient.setQueryData(key, data))
    },
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: tokenKeys.all })
      void queryClient.invalidateQueries({ queryKey: auditKeys.all })
    },
  })
}
