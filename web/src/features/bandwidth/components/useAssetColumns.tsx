import { TriangleAlert } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { AssetLink } from '@/components/data/AssetLink'
import type { DataTableColumn } from '@/components/data/DataTable'
import { Bitrate, Percent } from '@/components/data/Units'
import { UsageBar } from '@/components/data/UsageBar'
import { formatBitrate } from '@/lib/format'

import { BPS_PER_MBPS, type AssetRateRow } from '../lib/rates'

/** Columns of the per-asset table; `warnAt` is alerts.bandwidth_warn_pct. */
export function useAssetColumns(warnAt: number): DataTableColumn<AssetRateRow>[] {
  const { t } = useTranslation('bandwidth')
  return useMemo(
    () => [
      {
        id: 'asset',
        header: t('assets.asset'),
        // Takes the remaining width; containment lets long names truncate on phones.
        width: '100%',
        cell: (row) => (
          <div className="flex min-w-24 flex-col [contain:inline-size]">
            <AssetLink asset={row.asset} className="max-w-full" />
            <span className="text-2xs text-fg-subtle">
              {t(`common:assetKind.${row.asset.kind}`)}
            </span>
          </div>
        ),
        sortValue: (row) => row.asset.name.toLowerCase(),
      },
      {
        id: 'rx',
        header: t('live.inbound'),
        align: 'right',
        cell: (row) => <Bitrate bps={row.rx_bps} />,
        sortValue: (row) => row.rx_bps,
      },
      {
        id: 'tx',
        header: t('live.outbound'),
        align: 'right',
        cell: (row) => <Bitrate bps={row.tx_bps} />,
        sortValue: (row) => row.tx_bps,
      },
      {
        id: 'capacity',
        header: t('assets.capacity'),
        align: 'right',
        cell: (row) => <Bitrate mbps={row.capacity_mbps} className="text-fg-muted" />,
        sortValue: (row) => row.capacity_mbps,
        hideBelow: 'md',
      },
      {
        id: 'usage',
        header: t('assets.usage'),
        width: '14rem',
        cell: (row) => {
          const over = row.usage_pct !== null && row.usage_pct >= warnAt
          return row.capacity_mbps ? (
            <div className="flex items-center gap-2.5">
              <UsageBar
                used={Math.max(row.rx_bps, row.tx_bps)}
                total={row.capacity_mbps * BPS_PER_MBPS}
                format={(v) => formatBitrate(v)}
                warnAt={warnAt}
                critAt={Math.max(warnAt, 95)}
                showLegend={false}
                size="sm"
                className="min-w-16 flex-1 md:min-w-28 xl:min-w-36"
              />
              <span className="flex w-16 shrink-0 items-center justify-end gap-1 text-xs">
                {over ? (
                  <>
                    <TriangleAlert className="size-3.5 text-degraded" aria-hidden />
                    <span className="sr-only">{t('assets.overThreshold', { pct: warnAt })}</span>
                  </>
                ) : null}
                <Percent
                  value={row.usage_pct}
                  decimals={0}
                  className={over ? 'font-medium text-fg' : 'text-fg-muted'}
                />
              </span>
            </div>
          ) : (
            <span className="text-xs text-fg-faint">{t('assets.noCapacity')}</span>
          )
        },
        sortValue: (row) => row.usage_pct,
        hideBelow: 'sm',
      },
    ],
    [t, warnAt],
  )
}
