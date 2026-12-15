import { useMemo, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'

import type { StoragePool } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import { DataTable, type DataTableColumn } from '@/components/data/DataTable'
import type { PaginationProps } from '@/components/data/Pagination'
import { UsageBar } from '@/components/data/UsageBar'
import { Badge } from '@/components/ui/Badge'
import { cn } from '@/lib/cn'
import { formatPercent } from '@/lib/format'
import { TONE_CLASSES, usageTone } from '@/lib/status'

import { PoolActionsMenu } from './PoolActionsMenu'
import { PoolTypeBadge } from './PoolTypeBadge'

export interface PoolsTableProps {
  rows: readonly StoragePool[] | undefined
  loading: boolean
  error: unknown
  onRetry: () => void
  canWrite: boolean
  onEdit: (pool: StoragePool) => void
  onDelete: (pool: StoragePool) => void
  empty: ReactNode
  pagination: PaginationProps
}

/** Storage pools with their used / allocated / total bars. */
export function PoolsTable({
  rows,
  loading,
  error,
  onRetry,
  canWrite,
  onEdit,
  onDelete,
  empty,
  pagination,
}: PoolsTableProps) {
  const { t } = useTranslation('storage')
  const navigate = useNavigate()

  const columns = useMemo<DataTableColumn<StoragePool>[]>(() => {
    const list: DataTableColumn<StoragePool>[] = [
      {
        id: 'name',
        header: t('pools.columns.name'),
        className: 'max-w-64',
        cell: (p) => (
          <span className="flex min-w-0 flex-col gap-0.5">
            <span className="flex min-w-0 items-center gap-1.5">
              <Link
                to={`/storage/pools/${p.id}`}
                onClick={(e) => e.stopPropagation()}
                className="truncate rounded-xs font-medium text-fg underline-offset-2 hover:text-accent-ink hover:underline"
              >
                {p.name}
              </Link>
              {!p.enabled ? <Badge tone="unknown">{t('pools.disabled')}</Badge> : null}
            </span>
            {p.content.length > 0 ? (
              <span className="truncate font-mono text-2xs text-fg-subtle">
                {p.content.join(', ')}
              </span>
            ) : null}
          </span>
        ),
      },
      {
        id: 'type',
        header: t('pools.columns.type'),
        cell: (p) => <PoolTypeBadge type={p.type} />,
        hideBelow: 'sm',
      },
      {
        id: 'host',
        header: t('pools.columns.host'),
        hideBelow: 'lg',
        className: 'max-w-52',
        cell: (p) => (
          <span className="flex min-w-0 flex-col items-start gap-0.5">
            {p.asset ? (
              <AssetLink asset={p.asset} />
            ) : (
              <span className="text-fg-subtle">{t('pools.standalone')}</span>
            )}
            <span className="flex items-center gap-1">
              {p.shared ? (
                <Badge tone="accent" variant="outline">
                  {t('pools.shared')}
                </Badge>
              ) : null}
              {p.location ? (
                <span className="truncate text-2xs text-fg-subtle">{p.location.name}</span>
              ) : null}
            </span>
          </span>
        ),
      },
      {
        id: 'source',
        header: t('pools.columns.source'),
        hideBelow: 'xl',
        cell: (p) => <Badge variant="outline">{t(`source.${p.source}`)}</Badge>,
      },
      {
        id: 'capacity',
        header: t('pools.columns.capacity'),
        width: '18rem',
        hideBelow: 'md',
        cell: (p) => (
          <UsageBar
            used={p.used_bytes}
            total={p.total_bytes}
            allocated={p.allocation_count > 0 || p.allocated_bytes > 0 ? p.allocated_bytes : null}
            size="sm"
          />
        ),
      },
      {
        id: 'usage',
        header: t('pools.columns.usage'),
        align: 'right',
        cell: (p) => (
          <span
            className={cn(
              'font-medium',
              p.total_bytes > 0 && TONE_CLASSES[usageTone(p.usage_pct)].text,
            )}
          >
            {p.total_bytes > 0 ? formatPercent(p.usage_pct, { decimals: 0 }) : '—'}
          </span>
        ),
      },
    ]
    if (canWrite) {
      list.push({
        id: 'actions',
        header: <span className="sr-only">{t('pools.columns.actions')}</span>,
        align: 'right',
        width: '3rem',
        cell: (p) => <PoolActionsMenu pool={p} onEdit={onEdit} onDelete={onDelete} />,
      })
    }
    return list
  }, [t, canWrite, onEdit, onDelete])

  return (
    <DataTable
      caption={t('pools.caption')}
      columns={columns}
      rows={rows}
      getRowId={(p) => p.id}
      loading={loading}
      error={error}
      onRetry={onRetry}
      onRowClick={(p) => void navigate(`/storage/pools/${p.id}`)}
      empty={empty}
      pagination={pagination}
    />
  )
}
