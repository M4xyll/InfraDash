import { Network } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { BandwidthSummary } from '@/api/types'
import { DataTable } from '@/components/data/DataTable'
import { EmptyState } from '@/components/ui/EmptyState'
import { SectionHeader } from '@/components/ui/SectionHeader'
import { useLiveMetrics } from '@/lib/realtime'

import { withLiveRates, type AssetRateRow } from '../lib/rates'
import { useAssetColumns } from './useAssetColumns'

export interface AssetsTableProps {
  summary: BandwidthSummary | undefined
  loading: boolean
  error: unknown
  onRetry: () => void
  warnAt: number
  selectedId: string | null
  onSelect: (row: AssetRateRow) => void
}

/** Servers and VMs with live traffic, sortable; a row opens the asset's own history. */
export function AssetsTable({
  summary,
  loading,
  error,
  onRetry,
  warnAt,
  selectedId,
  onSelect,
}: AssetsTableProps) {
  const { t } = useTranslation('bandwidth')
  const live = useLiveMetrics()
  const rows = useMemo(
    () => (summary ? withLiveRates(summary.assets, live, summary.ts) : undefined),
    [summary, live],
  )
  const columns = useAssetColumns(warnAt)
  const alerts = rows?.filter((r) => r.usage_pct !== null && r.usage_pct >= warnAt).length ?? 0
  return (
    <section aria-labelledby="bandwidth-assets">
      <SectionHeader
        title={<span id="bandwidth-assets">{t('assets.title')}</span>}
        description={
          alerts > 0 ? (
            <span className="font-medium text-degraded">
              {t('assets.alerts', { count: alerts, pct: warnAt })}
            </span>
          ) : (
            t('assets.description', { pct: warnAt })
          )
        }
      />
      <DataTable<AssetRateRow>
        caption={t('assets.title')}
        columns={columns}
        rows={rows}
        getRowId={(r) => r.asset.id}
        loading={loading}
        error={error && !summary ? error : undefined}
        onRetry={onRetry}
        clientSort
        defaultClientSort="-rx"
        onRowClick={onSelect}
        rowClassName={(r) =>
          r.asset.id === selectedId ? 'bg-accent-soft hover:bg-accent-soft' : undefined
        }
        maxHeight="36rem"
        empty={
          <EmptyState
            size="compact"
            icon={<Network />}
            title={t('assets.empty')}
            description={t('assets.emptyHint')}
          />
        }
      />
    </section>
  )
}
