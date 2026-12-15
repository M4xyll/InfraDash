import { useCallback, useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'

import type { AuditEntry } from '@/api/types'
import { useListParams } from '@/components/data/useListParams'
import { PageHeader } from '@/components/ui/PageHeader'
import { useNow } from '@/lib/hooks/useNow'

import { useAuditLog } from '../api'
import { AuditDetailSheet } from '../components/audit/AuditDetailSheet'
import { AuditFilters } from '../components/audit/AuditFilters'
import { AuditTable } from '../components/audit/AuditTable'
import { useDialogState } from '../hooks/useDialogState'
import { AUDIT_FILTER_KEYS, buildAuditParams, type AuditFilterValues } from '../lib/auditFilters'

/** /admin/audit: who did what, and when. */
export function AuditLogPage() {
  const { t } = useTranslation('admin')
  const list = useListParams({ filters: AUDIT_FILTER_KEYS })
  const [, setSearchParams] = useSearchParams()
  // Relative ranges move with the clock, one minute at a time (stable query key in between).
  const now = Math.floor(useNow(60_000) / 60_000) * 60_000
  const values: AuditFilterValues = list.filters
  const params = useMemo(
    () => buildAuditParams(values, { limit: list.limit, offset: list.offset }, now),
    [values, list.limit, list.offset, now],
  )
  const audit = useAuditLog(params)
  const detail = useDialogState<AuditEntry>()

  const setFilters = useCallback(
    (next: Partial<Record<keyof AuditFilterValues, string | null>>) =>
      setSearchParams((prev) => {
        const p = new URLSearchParams(prev)
        for (const [key, value] of Object.entries(next)) {
          if (value) p.set(key, value)
          else p.delete(key)
        }
        p.delete('offset')
        return p
      }),
    [setSearchParams],
  )
  const setFilter = useCallback(
    (key: keyof AuditFilterValues, value: string | null) => setFilters({ [key]: value }),
    [setFilters],
  )

  const { show, onOpenChange } = detail
  return (
    <>
      <PageHeader title={t('audit.title')} description={t('audit.description')} />
      <AuditFilters values={values} setFilter={setFilter} setFilters={setFilters} />
      <AuditTable
        entries={audit.data?.items}
        loading={audit.isFetching}
        error={audit.error}
        onRetry={() => void audit.refetch()}
        pagination={{
          total: audit.data?.total ?? 0,
          limit: list.limit,
          offset: list.offset,
          onOffsetChange: list.setOffset,
          onLimitChange: list.setLimit,
        }}
        isFiltered={list.isFiltered}
        onClearFilters={list.clearFilters}
        onOpen={show}
      />
      <AuditDetailSheet
        open={detail.open}
        onOpenChange={onOpenChange}
        entry={detail.target}
        onFilterActor={(e) => {
          setFilters({ actor_type: e.actor_type, actor_id: e.actor_id })
          onOpenChange(false)
        }}
        onFilterTarget={(e) => {
          setFilters({ target_type: e.target_type, target_id: e.target_id })
          onOpenChange(false)
        }}
      />
    </>
  )
}
