import { keepPreviousData, useQuery } from '@tanstack/react-query'

import { api } from '@/api/client'
import type { AuditEntry, AuditListParams, List } from '@/api/types'

import { auditKeys } from './keys'

/** `GET /audit` [audit:read], newest first. */
export function useAuditLog(params: AuditListParams) {
  return useQuery({
    queryKey: auditKeys.list(params),
    queryFn: ({ signal }) => api.get<List<AuditEntry>>('/audit', { params, signal }),
    placeholderData: keepPreviousData,
  })
}
