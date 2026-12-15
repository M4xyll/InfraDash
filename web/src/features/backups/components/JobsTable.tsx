import { HardDriveDownload } from 'lucide-react'
import { useMemo, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import type { BackupJob } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import { DataTable, type DataTableColumn } from '@/components/data/DataTable'
import type { PaginationProps } from '@/components/data/Pagination'
import { StatusBadge } from '@/components/data/StatusBadge'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Bytes } from '@/components/data/Units'
import { Badge } from '@/components/ui/Badge'
import { EMPTY_VALUE } from '@/lib/format'

import { JOB_STATUS_ORDER } from '../lib/targetTypes'
import { JobActionsMenu } from './JobActionsMenu'

export interface JobsTableProps {
  rows: readonly BackupJob[] | undefined
  loading: boolean
  error: unknown
  onRetry: () => void
  canWrite: boolean
  /** Sort locally (only when every matching job is on screen). */
  clientSort: boolean
  onEdit: (job: BackupJob) => void
  onReport: (job: BackupJob) => void
  onToggle: (job: BackupJob) => void
  onDelete: (job: BackupJob) => void
  empty: ReactNode
  pagination: PaginationProps
}

/** Backup jobs: what is protected, where it goes, and how the last run went. */
export function JobsTable({
  rows,
  loading,
  error,
  onRetry,
  canWrite,
  clientSort,
  onEdit,
  onReport,
  onToggle,
  onDelete,
  empty,
  pagination,
}: JobsTableProps) {
  const { t } = useTranslation('backups')

  const columns = useMemo<DataTableColumn<BackupJob>[]>(
    () => [
      {
        // The target rides under the name: a separate column did not fit next to
        // the status message on laptop widths, and phones now see it too.
        id: 'name',
        header: t('jobs.columns.name'),
        sortValue: (j) => j.name.toLowerCase(),
        cell: (j) => (
          <span className="flex max-w-32 min-w-0 flex-col gap-0.5 sm:max-w-64">
            <span className="flex min-w-0 items-center gap-1.5">
              {canWrite ? (
                <button
                  type="button"
                  onClick={(e) => {
                    e.stopPropagation()
                    onEdit(j)
                  }}
                  className="truncate rounded-xs text-left font-medium text-fg underline-offset-2 hover:text-accent-ink hover:underline"
                >
                  {j.name}
                </button>
              ) : (
                <span className="truncate font-medium">{j.name}</span>
              )}
              {!j.enabled ? <Badge tone="unknown">{t('jobs.paused')}</Badge> : null}
            </span>
            <span className="flex min-w-0 items-center gap-1 text-2xs text-fg-subtle">
              <HardDriveDownload aria-hidden className="size-3 shrink-0" />
              <span className="sr-only">{t('jobs.columns.target')} </span>
              <span className="truncate">{j.target.name}</span>
            </span>
          </span>
        ),
      },
      {
        id: 'asset',
        header: t('jobs.columns.asset'),
        hideBelow: 'md',
        className: 'max-w-48',
        sortValue: (j) => j.asset?.name.toLowerCase() ?? null,
        cell: (j) =>
          j.asset ? (
            <AssetLink asset={j.asset} />
          ) : (
            <span className="text-fg-faint">{EMPTY_VALUE}</span>
          ),
      },
      {
        // Schedule and retention share a cell: both are short reference text and
        // separate columns pushed the table past desktop widths.
        id: 'policy',
        header: t('jobs.columns.policy'),
        hideBelow: 'xl',
        cell: (j) =>
          j.schedule || j.retention ? (
            <span className="flex max-w-36 min-w-0 flex-col gap-0.5">
              <span className="truncate font-mono text-xs text-fg-muted" title={j.schedule}>
                {j.schedule || EMPTY_VALUE}
              </span>
              {j.retention ? (
                <span className="truncate text-2xs text-fg-subtle" title={j.retention}>
                  {t('jobs.retentionValue', { value: j.retention })}
                </span>
              ) : null}
            </span>
          ) : (
            <span className="text-fg-faint">{EMPTY_VALUE}</span>
          ),
      },
      {
        id: 'last_run',
        header: t('jobs.columns.lastRun'),
        // Below xl the run time moves into the status cell (see below).
        hideBelow: 'xl',
        sortValue: (j) => (j.last_run_at ? Date.parse(j.last_run_at) : null),
        cell: (j) => (
          <TimeAgo date={j.last_run_at} fallback={t('jobs.never')} className="text-fg-muted" />
        ),
      },
      {
        id: 'status',
        header: t('jobs.columns.status'),
        sortValue: (j) => JOB_STATUS_ORDER[j.last_status],
        // The script's message explains a failure: show it, not just on hover.
        // Widths step down at xl, where the policy and last-run columns appear.
        cell: (j) => (
          <span className="flex max-w-28 min-w-0 flex-col items-start gap-0.5 sm:max-w-44 xl:max-w-40 2xl:max-w-56">
            <StatusBadge kind="backup" status={j.last_status} />
            <span
              className="w-full truncate text-2xs text-fg-subtle"
              title={j.last_message || undefined}
            >
              <TimeAgo date={j.last_run_at} fallback={t('jobs.never')} className="xl:hidden" />
              {j.last_message ? (
                <>
                  <span aria-hidden className="xl:hidden">
                    {' · '}
                  </span>
                  {j.last_message}
                </>
              ) : null}
            </span>
          </span>
        ),
      },
      {
        id: 'size',
        header: t('jobs.columns.size'),
        align: 'right',
        hideBelow: 'sm',
        sortValue: (j) => j.last_size_bytes,
        cell: (j) =>
          j.last_size_bytes === null ? (
            <span className="text-fg-faint">{EMPTY_VALUE}</span>
          ) : (
            <Bytes value={j.last_size_bytes} />
          ),
      },
      {
        id: 'actions',
        header: <span className="sr-only">{t('jobs.columns.actions')}</span>,
        align: 'right',
        width: '3rem',
        cell: (j) => (
          <JobActionsMenu
            job={j}
            canWrite={canWrite}
            onEdit={onEdit}
            onReport={onReport}
            onToggle={onToggle}
            onDelete={onDelete}
          />
        ),
      },
    ],
    [t, canWrite, onEdit, onReport, onToggle, onDelete],
  )

  return (
    <DataTable
      caption={t('jobs.caption')}
      columns={columns}
      rows={rows}
      getRowId={(j) => j.id}
      loading={loading}
      error={error}
      onRetry={onRetry}
      clientSort={clientSort}
      onRowClick={canWrite ? onEdit : undefined}
      rowClassName={(j) => (j.enabled ? undefined : '[&>td]:text-fg-muted')}
      empty={empty}
      pagination={pagination}
    />
  )
}
