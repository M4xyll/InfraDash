import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import type { BandwidthHistory } from '@/api/types'
import { Bitrate } from '@/components/data/Units'

import { LiveRates } from './LiveRates'

export interface BandwidthStatsProps {
  rx: number | null | undefined
  tx: number | null | undefined
  stats: BandwidthHistory['stats'] | null
}

/** Live rates followed by the peak and 95th percentile of the range. */
export function BandwidthStats({ rx, tx, stats }: BandwidthStatsProps) {
  const { t } = useTranslation('dashboard')
  return (
    <dl className="grid grid-cols-2 gap-x-6 gap-y-3 sm:flex sm:flex-wrap sm:items-end">
      <Stat label={t('bandwidth.stats.now')} className="col-span-2">
        <LiveRates rx={rx} tx={tx} className="text-lg font-semibold text-fg" />
      </Stat>
      {stats ? (
        <>
          <Stat label={t('bandwidth.stats.peak')}>
            <Bitrate bps={Math.max(stats.rx_max, stats.tx_max)} />
          </Stat>
          <Stat label={t('bandwidth.stats.p95')}>
            <Bitrate bps={Math.max(stats.rx_p95, stats.tx_p95)} />
          </Stat>
        </>
      ) : null}
    </dl>
  )
}

function Stat({
  label,
  children,
  className,
}: {
  label: string
  children: ReactNode
  className?: string
}) {
  return (
    <div className={className}>
      <dt className="text-2xs font-medium tracking-wide text-fg-subtle uppercase">{label}</dt>
      <dd className="mt-0.5 text-sm text-fg-muted">{children}</dd>
    </div>
  )
}
