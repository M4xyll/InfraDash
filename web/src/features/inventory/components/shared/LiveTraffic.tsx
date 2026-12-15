import { ArrowDown, ArrowUp } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { Asset } from '@/api/types'
import { Bitrate } from '@/components/data/Units'
import { cn } from '@/lib/cn'

import { useAssetLive } from '../../hooks/useAssetLive'

/** Live inbound / outbound rates of one asset. */
export function LiveTraffic({
  asset,
  layout = 'stack',
  className,
}: {
  asset: Pick<Asset, 'id' | 'live'>
  layout?: 'stack' | 'inline'
  className?: string
}) {
  const { t } = useTranslation('inventory')
  const live = useAssetLive(asset)
  return (
    <div
      className={cn(
        'flex text-xs',
        layout === 'stack' ? 'flex-col items-end gap-0.5' : 'items-center gap-3',
        className,
      )}
    >
      <span className="inline-flex items-center gap-1" title={t('live.inbound')}>
        <ArrowDown className="size-3 text-chart-1" aria-hidden />
        <span className="sr-only">{t('live.inbound')}</span>
        <Bitrate bps={live?.net_rx_bps ?? null} />
      </span>
      <span className="inline-flex items-center gap-1" title={t('live.outbound')}>
        <ArrowUp className="size-3 text-chart-2" aria-hidden />
        <span className="sr-only">{t('live.outbound')}</span>
        <Bitrate bps={live?.net_tx_bps ?? null} />
      </span>
    </div>
  )
}
