import { Layers, Lock, MoreHorizontal, Pencil, Plus, Trash2 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { StorageAllocation, StoragePool } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import { DataTable, type DataTableColumn } from '@/components/data/DataTable'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Bytes } from '@/components/data/Units'
import { Badge } from '@/components/ui/Badge'
import { Button } from '@/components/ui/Button'
import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/DropdownMenu'
import { EmptyState } from '@/components/ui/EmptyState'
import { IconButton } from '@/components/ui/IconButton'
import { SectionHeader } from '@/components/ui/SectionHeader'
import { notify } from '@/components/ui/toast'
import { cn } from '@/lib/cn'
import { EMPTY_VALUE, formatBytes, formatPercent } from '@/lib/format'

import { useAllocationList, useDeleteAllocation } from '../api'
import { AllocationFormDialog } from './AllocationFormDialog'

const PAGE_SIZE = 50

export interface AllocationsSectionProps {
  pool: StoragePool
  canWrite: boolean
  /** Bumped by the page header's "Add allocation" button. */
  createSignal: number
}

/** What is carved out of the pool: disks, volumes and shares, with their sizes. */
export function AllocationsSection({ pool, canWrite, createSignal }: AllocationsSectionProps) {
  const { t } = useTranslation('storage')
  const [offset, setOffset] = useState(0)
  const query = useAllocationList({ pool_id: pool.id, limit: PAGE_SIZE, offset })
  const remove = useDeleteAllocation()
  const [form, setForm] = useState<{ open: boolean; allocation: StorageAllocation | null }>({
    open: false,
    allocation: null,
  })
  const [deleting, setDeleting] = useState<{ open: boolean; allocation: StorageAllocation | null }>(
    {
      open: false,
      allocation: null,
    },
  )

  // Open the create dialog when the page header asks for it.
  const [seenSignal, setSeenSignal] = useState(createSignal)
  if (createSignal !== seenSignal) {
    setSeenSignal(createSignal)
    setForm({ open: true, allocation: null })
  }

  const columns = useMemo<DataTableColumn<StorageAllocation>[]>(() => {
    const list: DataTableColumn<StorageAllocation>[] = [
      {
        id: 'name',
        header: t('allocations.columns.name'),
        className: 'max-w-64',
        cell: (a) => (
          <span
            className={cn('block truncate font-mono text-[0.8rem]', !a.name && 'text-fg-faint')}
          >
            {a.name || EMPTY_VALUE}
          </span>
        ),
      },
      {
        id: 'asset',
        header: t('allocations.columns.asset'),
        className: 'max-w-56',
        cell: (a) =>
          a.asset ? (
            <AssetLink asset={a.asset} />
          ) : (
            <span className="text-fg-faint">{EMPTY_VALUE}</span>
          ),
      },
      {
        id: 'size',
        header: t('allocations.columns.size'),
        align: 'right',
        cell: (a) => <Bytes value={a.size_bytes} className="font-medium" />,
      },
      {
        id: 'share',
        header: t('allocations.columns.share'),
        align: 'right',
        hideBelow: 'sm',
        cell: (a) =>
          pool.total_bytes > 0 ? (
            <span className="text-fg-muted">
              {formatPercent((a.size_bytes / pool.total_bytes) * 100)}
            </span>
          ) : (
            <span className="text-fg-faint">{EMPTY_VALUE}</span>
          ),
      },
      {
        id: 'source',
        header: t('allocations.columns.source'),
        hideBelow: 'md',
        cell: (a) => <Badge variant="outline">{t(`source.${a.source}`)}</Badge>,
      },
      {
        id: 'notes',
        header: t('allocations.columns.notes'),
        hideBelow: 'xl',
        className: 'max-w-64',
        cell: (a) => (
          <span className={cn('block truncate text-fg-muted', !a.notes && 'text-fg-faint')}>
            {a.notes || EMPTY_VALUE}
          </span>
        ),
      },
      {
        id: 'updated',
        header: t('allocations.columns.updated'),
        align: 'right',
        hideBelow: 'lg',
        cell: (a) => <TimeAgo date={a.updated_at} className="text-xs text-fg-subtle" />,
      },
    ]
    if (canWrite) {
      list.push({
        id: 'actions',
        header: <span className="sr-only">{t('allocations.columns.actions')}</span>,
        align: 'right',
        width: '3rem',
        cell: (a) =>
          a.source === 'manual' ? (
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <IconButton
                  label={t('allocations.actions', { name: a.name || formatBytes(a.size_bytes) })}
                  icon={<MoreHorizontal />}
                  size="sm"
                  tooltip={false}
                />
              </DropdownMenuTrigger>
              <DropdownMenuContent>
                <DropdownMenuItem
                  icon={<Pencil />}
                  onSelect={() => setForm({ open: true, allocation: a })}
                >
                  {t('allocations.edit')}
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem
                  icon={<Trash2 />}
                  tone="danger"
                  onSelect={() => setDeleting({ open: true, allocation: a })}
                >
                  {t('allocations.delete')}
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          ) : (
            <span
              title={t('allocations.discovered', { source: t(`source.${a.source}`) })}
              className="inline-grid size-7 place-items-center text-fg-faint"
            >
              <Lock aria-hidden className="size-3.5" />
              <span className="sr-only">
                {t('allocations.discovered', { source: t(`source.${a.source}`) })}
              </span>
            </span>
          ),
      })
    }
    return list
  }, [t, canWrite, pool.total_bytes])

  return (
    <section aria-labelledby="pool-allocations-title">
      <SectionHeader
        title={<span id="pool-allocations-title">{t('allocations.title')}</span>}
        description={t('allocations.description')}
      />
      <DataTable
        caption={t('allocations.title')}
        columns={columns}
        rows={query.data?.items}
        getRowId={(a) => a.id}
        loading={query.isFetching}
        error={query.error}
        onRetry={() => void query.refetch()}
        density="compact"
        empty={
          <EmptyState
            size="compact"
            icon={<Layers />}
            title={t('allocations.empty.title')}
            description={t('allocations.empty.description')}
            action={
              canWrite ? (
                <Button
                  size="sm"
                  variant="primary"
                  icon={<Plus />}
                  onClick={() => setForm({ open: true, allocation: null })}
                >
                  {t('allocations.add')}
                </Button>
              ) : undefined
            }
          />
        }
        pagination={{
          total: query.data?.total ?? 0,
          limit: PAGE_SIZE,
          offset,
          onOffsetChange: setOffset,
        }}
      />
      <AllocationFormDialog
        pool={pool}
        allocation={form.allocation}
        open={form.open}
        onOpenChange={(open) => setForm((f) => ({ ...f, open }))}
      />
      <ConfirmDialog
        open={deleting.open}
        onOpenChange={(open) => setDeleting((d) => ({ ...d, open }))}
        title={t('allocations.deleteTitle')}
        description={t('allocations.deleteDescription', {
          name: deleting.allocation?.name || formatBytes(deleting.allocation?.size_bytes),
        })}
        confirmLabel={t('allocations.delete')}
        onConfirm={async () => {
          if (!deleting.allocation) return
          await remove.mutateAsync(deleting.allocation.id)
          notify.success(t('allocations.deleted'))
        }}
      />
    </section>
  )
}
