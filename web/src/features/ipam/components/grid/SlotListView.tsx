import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { SubnetSlot } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import { DataTable, type DataTableColumn } from '@/components/data/DataTable'
import { StatusBadge } from '@/components/data/StatusBadge'
import { cn } from '@/lib/cn'
import { EMPTY_VALUE } from '@/lib/format'

import { isActionableSlot } from '../../lib/slotStyles'

export interface SlotListViewProps {
  slots: readonly SubnetSlot[] | undefined
  loading: boolean
  error: unknown
  onRetry: () => void
  hideFree: boolean
  canWrite: boolean
  onActivate: (slot: SubnetSlot) => void
  caption: string
}

/** Table alternative to the grid for the current block (screen readers, copy/paste). */
export function SlotListView({
  slots,
  loading,
  error,
  onRetry,
  hideFree,
  canWrite,
  onActivate,
  caption,
}: SlotListViewProps) {
  const { t } = useTranslation('ipam')
  const rows = useMemo(
    () => (hideFree ? slots?.filter((s) => s.status !== 'free') : slots),
    [slots, hideFree],
  )
  const columns = useMemo<DataTableColumn<SubnetSlot>[]>(
    () => [
      {
        id: 'address',
        header: t('addresses.columns.address'),
        cell: (s) => <span className="font-mono text-[0.8rem]">{s.address}</span>,
      },
      {
        id: 'status',
        header: t('addresses.columns.status'),
        cell: (s) => <StatusBadge status={s.status} kind="ip" />,
      },
      {
        id: 'asset',
        header: t('addresses.columns.asset'),
        cell: (s) => (s.ip?.asset ? <AssetLink asset={s.ip.asset} /> : <Faint />),
      },
      {
        id: 'dns',
        header: t('addresses.columns.dns'),
        hideBelow: 'md',
        cell: (s) => (
          <span className={cn('font-mono text-[0.78rem]', !s.ip?.dns_name && 'text-fg-faint')}>
            {s.ip?.dns_name || EMPTY_VALUE}
          </span>
        ),
      },
      {
        id: 'description',
        header: t('addresses.columns.description'),
        hideBelow: 'lg',
        className: 'max-w-72',
        cell: (s) => (
          <span
            className={cn('block truncate text-fg-muted', !s.ip?.description && 'text-fg-faint')}
          >
            {s.ip?.description || EMPTY_VALUE}
          </span>
        ),
      },
    ],
    [t],
  )
  return (
    <DataTable
      caption={caption}
      columns={columns}
      rows={rows}
      getRowId={(s) => s.address}
      loading={loading}
      error={error}
      onRetry={onRetry}
      density="compact"
      maxHeight="36rem"
      onRowClick={canWrite ? (s) => isActionableSlot(s.status) && onActivate(s) : undefined}
      rowClassName={(s) => (s.status === 'free' ? 'text-fg-subtle' : undefined)}
      empty={<p className="px-4 py-10 text-center text-sm text-fg-subtle">{t('grid.listEmpty')}</p>}
    />
  )
}

function Faint() {
  return <span className="text-fg-faint">{EMPTY_VALUE}</span>
}
