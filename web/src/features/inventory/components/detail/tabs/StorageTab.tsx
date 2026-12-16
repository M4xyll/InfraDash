import { Database, HardDrive } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { StorageAllocation } from '@/api/types'
import { DataTable, type DataTableColumn } from '@/components/data/DataTable'
import { Bytes } from '@/components/data/Units'
import { UsageBar } from '@/components/data/UsageBar'
import { Badge } from '@/components/ui/Badge'
import { EmptyState } from '@/components/ui/EmptyState'
import { ErrorState } from '@/components/ui/ErrorState'
import { SectionHeader } from '@/components/ui/SectionHeader'
import { Skeleton } from '@/components/ui/Skeleton'
import { EMPTY_VALUE } from '@/lib/format'

import { useAssetAllocations, useAssetPools } from '../../../relatedApi'
import { SmartSection } from './SmartSection'

/** Storage pools hosted by the asset and the allocations (disks) it consumes. */
export function StorageTab({ assetId }: { assetId: string }) {
  const { t } = useTranslation('inventory')
  const pools = useAssetPools(assetId, { enabled: true })
  const allocations = useAssetAllocations(assetId, { enabled: true })
  const columns = useMemo<DataTableColumn<StorageAllocation>[]>(
    () => [
      {
        id: 'name',
        header: t('storage.allocation'),
        sortValue: (a) => a.name,
        cell: (a) => <span className="font-mono text-[0.8rem]">{a.name || EMPTY_VALUE}</span>,
      },
      {
        id: 'pool',
        header: t('storage.pool'),
        sortValue: (a) => a.pool.name,
        cell: (a) => (
          <Link
            to={`/storage/pools/${a.pool.id}`}
            onClick={(e) => e.stopPropagation()}
            className="underline-offset-2 hover:text-accent-ink hover:underline"
          >
            {a.pool.name}
          </Link>
        ),
      },
      {
        id: 'size',
        header: t('storage.size'),
        align: 'right',
        sortValue: (a) => a.size_bytes,
        cell: (a) => <Bytes value={a.size_bytes} />,
      },
      {
        id: 'source',
        header: t('columns.source'),
        hideBelow: 'md',
        cell: (a) => <span className="text-sm text-fg-muted">{t(`source.${a.source}`)}</span>,
      },
    ],
    [t],
  )
  const poolItems = pools.data?.items

  return (
    <div className="flex flex-col gap-6">
      <section>
        <SectionHeader title={t('storage.pools')} description={t('storage.poolsDescription')} />
        {pools.error ? (
          <div className="panel">
            <ErrorState error={pools.error} onRetry={() => void pools.refetch()} size="compact" />
          </div>
        ) : !poolItems ? (
          <div className="grid gap-3 md:grid-cols-2">
            <Skeleton className="h-28 rounded-lg" />
            <Skeleton className="h-28 rounded-lg" />
          </div>
        ) : poolItems.length === 0 ? (
          <div className="panel">
            <EmptyState size="compact" icon={<Database />} title={t('storage.noPools')} />
          </div>
        ) : (
          <ul className="grid gap-3 md:grid-cols-2 2xl:grid-cols-3">
            {poolItems.map((pool) => (
              <li key={pool.id} className="flex flex-col gap-3 panel p-4">
                <div className="flex items-start justify-between gap-2">
                  <Link
                    to={`/storage/pools/${pool.id}`}
                    className="min-w-0 truncate font-medium text-fg underline-offset-2 hover:text-accent-ink hover:underline"
                  >
                    {pool.name}
                  </Link>
                  <span className="flex shrink-0 gap-1">
                    <Badge mono>{pool.type}</Badge>
                    {pool.shared ? <Badge tone="accent">{t('storage.shared')}</Badge> : null}
                  </span>
                </div>
                <UsageBar
                  used={pool.used_bytes}
                  total={pool.total_bytes}
                  allocated={pool.allocated_bytes > 0 ? pool.allocated_bytes : null}
                />
                <p className="text-xs text-fg-subtle">
                  {t('storage.allocations', { count: pool.allocation_count })}
                </p>
              </li>
            ))}
          </ul>
        )}
      </section>
      <section>
        <SectionHeader
          title={t('storage.consumed')}
          description={t('storage.consumedDescription')}
        />
        <DataTable<StorageAllocation>
          caption={t('storage.consumed')}
          columns={columns}
          rows={allocations.data?.items}
          getRowId={(a) => a.id}
          loading={allocations.isPending}
          error={allocations.error}
          onRetry={() => void allocations.refetch()}
          clientSort
          defaultClientSort="-size"
          density="compact"
          skeletonRows={3}
          empty={
            <EmptyState size="compact" icon={<HardDrive />} title={t('storage.noAllocations')} />
          }
        />
      </section>
      <SmartSection assetId={assetId} />
    </div>
  )
}
