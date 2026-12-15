import { ArrowDownLeft, ArrowUpRight, ExternalLink } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { TimeRange } from '@/api/types'
import { AssetIcon } from '@/components/data/AssetIcon'
import { TimeRangePicker } from '@/components/data/TimeRangePicker'
import { Bitrate, Bytes } from '@/components/data/Units'
import { Button } from '@/components/ui/Button'
import { ErrorState } from '@/components/ui/ErrorState'
import { Sheet, SheetContent } from '@/components/ui/Sheet'
import { formatMbps } from '@/lib/format'
import { useLiveMetrics } from '@/lib/realtime'

import { useBandwidthHistory } from '../api'
import type { AssetRateRow } from '../lib/rates'
import { HistoryChart } from './HistoryChart'

export interface AssetHistorySheetProps {
  row: AssetRateRow | null
  open: boolean
  onOpenChange: (open: boolean) => void
  range: TimeRange
  onRangeChange: (range: TimeRange) => void
}

/** History of one server or VM, opened from the per-asset table. */
export function AssetHistorySheet({
  row,
  open,
  onOpenChange,
  range,
  onRangeChange,
}: AssetHistorySheetProps) {
  const { t } = useTranslation('bandwidth')
  const history = useBandwidthHistory(row?.asset.id ?? null, range, {
    enabled: open && row !== null,
  })
  const stats = history.data?.stats
  // Live sample of this asset, when the agent reports one.
  const sample = useLiveMetrics(row?.asset.id ?? '')
  const rx = sample?.net_rx_bps ?? row?.rx_bps
  const tx = sample?.net_tx_bps ?? row?.tx_bps
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        size="lg"
        icon={row ? <AssetIcon kind={row.asset.kind} /> : null}
        title={row?.asset.name ?? ''}
        description={
          row?.capacity_mbps
            ? t('sheet.description', { capacity: formatMbps(row.capacity_mbps) })
            : t('sheet.descriptionNoCapacity')
        }
      >
        {row ? (
          <div className="flex flex-col gap-5">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <dl className="flex gap-6">
                <div>
                  <dt className="flex items-center gap-1 text-xs text-fg-subtle">
                    <ArrowDownLeft
                      className="size-3.5"
                      style={{ color: 'var(--c-chart-1)' }}
                      aria-hidden
                    />
                    {t('live.inbound')}
                  </dt>
                  <dd className="text-xl font-display text-fg">
                    <Bitrate bps={rx} />
                  </dd>
                </div>
                <div>
                  <dt className="flex items-center gap-1 text-xs text-fg-subtle">
                    <ArrowUpRight
                      className="size-3.5"
                      style={{ color: 'var(--c-chart-2)' }}
                      aria-hidden
                    />
                    {t('live.outbound')}
                  </dt>
                  <dd className="text-xl font-display text-fg">
                    <Bitrate bps={tx} />
                  </dd>
                </div>
              </dl>
              <TimeRangePicker value={range} onChange={onRangeChange} size="sm" />
            </div>
            {history.isError && !history.data ? (
              <ErrorState
                error={history.error}
                onRetry={() => void history.refetch()}
                size="compact"
              />
            ) : (
              <HistoryChart
                history={history.data}
                range={range}
                capacityMbps={row.capacity_mbps}
                loading={history.isPending}
                height={240}
              />
            )}
            <dl className="grid grid-cols-2 gap-x-6 gap-y-3 rounded-lg border border-line-subtle bg-surface-2/40 p-4 text-sm sm:grid-cols-4">
              {(
                [
                  ['stats.avg', stats?.rx_avg, stats?.tx_avg, 'rate'],
                  ['stats.max', stats?.rx_max, stats?.tx_max, 'rate'],
                  ['stats.p95', stats?.rx_p95, stats?.tx_p95, 'rate'],
                  ['stats.total', stats?.rx_bytes, stats?.tx_bytes, 'bytes'],
                ] as const
              ).map(([key, rxValue, txValue, unit]) => (
                <div key={key} className="flex min-w-0 flex-col gap-0.5">
                  <dt className="text-xs text-fg-subtle">{t(key)}</dt>
                  <dd className="flex flex-col text-xs text-fg-muted">
                    <span className="flex items-center gap-1">
                      <ArrowDownLeft className="size-3" aria-hidden />
                      <span className="sr-only">{t('live.inbound')}</span>
                      {unit === 'rate' ? <Bitrate bps={rxValue} /> : <Bytes value={rxValue} />}
                    </span>
                    <span className="flex items-center gap-1">
                      <ArrowUpRight className="size-3" aria-hidden />
                      <span className="sr-only">{t('live.outbound')}</span>
                      {unit === 'rate' ? <Bitrate bps={txValue} /> : <Bytes value={txValue} />}
                    </span>
                  </dd>
                </div>
              ))}
            </dl>
            <Button asChild variant="outline" className="self-start">
              <Link to={`/assets/${row.asset.id}`}>
                {t('sheet.openAsset')}
                <ExternalLink aria-hidden />
              </Link>
            </Button>
          </div>
        ) : null}
      </SheetContent>
    </Sheet>
  )
}
