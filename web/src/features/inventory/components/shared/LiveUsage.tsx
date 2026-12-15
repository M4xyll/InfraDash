import { useTranslation } from 'react-i18next'

import type { Asset } from '@/api/types'
import { cn } from '@/lib/cn'

import { useAssetLive } from '../../hooks/useAssetLive'
import { memoryPct } from '../../lib/format'

import { MiniMeter } from './MiniMeter'

/** Live CPU and memory bars of one asset (re-renders on its own samples only). */
export function LiveUsage({
  asset,
  className,
}: {
  asset: Pick<Asset, 'id' | 'live'>
  className?: string
}) {
  const { t } = useTranslation('inventory')
  const live = useAssetLive(asset)
  return (
    <div className={cn('flex min-w-28 flex-col gap-1', className)}>
      <MiniMeter
        label={t('live.cpuShort')}
        ariaLabel={t('live.cpuUsage')}
        value={live?.cpu_pct ?? null}
      />
      <MiniMeter
        label={t('live.ramShort')}
        ariaLabel={t('live.memoryUsage')}
        value={memoryPct(live)}
      />
    </div>
  )
}
