import { keepPreviousData, useQuery } from '@tanstack/react-query'

import { api } from '@/api/client'
import { queryKeys } from '@/api/queryKeys'
import type { Items, SearchResult } from '@/api/types'

/** `GET /search?q&limit` — disabled until `q` has at least 2 characters. */
export function useSearch(q: string, limit = 12) {
  const query = q.trim()
  return useQuery({
    queryKey: queryKeys.search(query, limit),
    queryFn: ({ signal }) =>
      api.get<Items<SearchResult>>('/search', { params: { q: query, limit }, signal }),
    enabled: query.length >= 2,
    staleTime: 30_000,
    placeholderData: keepPreviousData,
  })
}
