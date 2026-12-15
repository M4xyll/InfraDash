import { useQuery } from '@tanstack/react-query'

import { api } from '@/api/client'
import { queryKeys } from '@/api/queryKeys'
import type { PublicSettings } from '@/api/types'

/** `GET /settings/public` (any authenticated caller). */
export function usePublicSettings(options: { enabled?: boolean } = {}) {
  return useQuery({
    queryKey: queryKeys.publicSettings,
    queryFn: ({ signal }) => api.get<PublicSettings>('/settings/public', { signal }),
    staleTime: 5 * 60_000,
    enabled: options.enabled ?? true,
  })
}
