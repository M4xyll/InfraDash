import { ScrollText } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { AuditEntry } from '@/api/types'
import { DataTable, type DataTableColumn } from '@/components/data/DataTable'
import type { PaginationProps } from '@/components/data/Pagination'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { EMPTY_VALUE, formatDateTime } from '@/lib/format'

import { ActorLabel } from './ActorLabel'
import { AuditResultBadge } from './AuditResultBadge'
import { useAuditActionLabel } from './useAuditActionLabel'

export interface AuditTableProps {
  entries: readonly AuditEntry[] | undefined
  loading: boolean
  error: unknown
  onRetry: () => void
  pagination: PaginationProps
  isFiltered: boolean
  onClearFilters: () => void
  onOpen: (entry: AuditEntry) => void
}

/** Audit entries, newest first; a row opens the full entry. */
export function AuditTable({
  entries,
  loading,
  error,
  onRetry,
  pagination,
  isFiltered,
  onClearFilters,
  onOpen,
}: AuditTableProps) {
  const { t } = useTranslation('admin')
  const actionLabel = useAuditActionLabel()
  const columns = useMemo<DataTableColumn<AuditEntry>[]>(
    () => [
      {
        id: 'time',
        header: t('audit.columns.time'),
        width: '9rem',
        cell: (e) => (
          <span className="flex flex-col">
            <TimeAgo date={e.occurred_at} className="text-fg" />
            <span className="numeric text-2xs text-fg-subtle">{formatDateTime(e.occurred_at)}</span>
          </span>
        ),
      },
      {
        id: 'actor',
        header: t('audit.columns.actor'),
        cell: (e) => <ActorLabel type={e.actor_type} label={e.actor_label} />,
      },
      {
        id: 'action',
        header: t('audit.columns.action'),
        cell: (e) => {
          const label = actionLabel(e.action)
          return (
            <span className="flex min-w-0 flex-col">
              {/* The row is clickable; this button is its keyboard-reachable primary control. */}
              <button
                type="button"
                onClick={(ev) => {
                  ev.stopPropagation()
                  onOpen(e)
                }}
                className="w-fit max-w-full truncate rounded-xs text-left font-mono text-xs text-fg hover:text-accent-ink"
              >
                {e.action}
              </button>
              {label ? <span className="truncate text-2xs text-fg-subtle">{label}</span> : null}
            </span>
          )
        },
      },
      {
        id: 'target',
        header: t('audit.columns.target'),
        hideBelow: 'md',
        cell: (e) =>
          e.target_type ? (
            <span className="flex min-w-0 flex-col">
              <span className="truncate text-fg-muted">
                {t(`audit.targetTypes.${e.target_type}`, { defaultValue: e.target_type })}
              </span>
              {e.target_id ? (
                <span
                  className="max-w-40 truncate font-mono text-2xs text-fg-subtle"
                  title={e.target_id}
                >
                  {e.target_id}
                </span>
              ) : null}
            </span>
          ) : (
            <span className="text-fg-faint">{EMPTY_VALUE}</span>
          ),
      },
      {
        id: 'ip',
        header: t('audit.columns.ip'),
        hideBelow: 'lg',
        cell: (e) =>
          e.ip ? (
            <span className="font-mono text-xs text-fg-muted">{e.ip}</span>
          ) : (
            <span className="text-fg-faint">{EMPTY_VALUE}</span>
          ),
      },
      {
        id: 'result',
        header: t('audit.columns.result'),
        align: 'right',
        cell: (e) => <AuditResultBadge success={e.success} />,
      },
    ],
    [t, actionLabel, onOpen],
  )
  return (
    <DataTable
      caption={t('audit.title')}
      columns={columns}
      rows={entries}
      getRowId={(e) => String(e.id)}
      loading={loading}
      error={error}
      onRetry={onRetry}
      pagination={pagination}
      density="compact"
      onRowClick={onOpen}
      rowClassName={(e) => (e.success ? undefined : 'bg-down-soft/40')}
      empty={
        <EmptyState
          size="compact"
          icon={<ScrollText />}
          title={isFiltered ? t('audit.empty.filteredTitle') : t('audit.empty.title')}
          description={
            isFiltered ? t('audit.empty.filteredDescription') : t('audit.empty.description')
          }
          action={
            isFiltered ? (
              <Button size="sm" onClick={onClearFilters}>
                {t('common:filters.clearAll')}
              </Button>
            ) : undefined
          }
        />
      }
    />
  )
}
