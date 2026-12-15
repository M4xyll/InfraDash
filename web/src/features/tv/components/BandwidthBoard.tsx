import { Activity } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { BandwidthPoint } from '@/api/types'

import { TrafficChart } from './TrafficChart'
import { TvGauge } from './TvGauge'
import { TvLabel, TvPanel } from './TvPanel'

export interface BandwidthBoardProps {
  rx: number | null | undefined
  tx: number | null | undefined
  capacityMbps: number | null | undefined
  warnAt: number
  points: readonly BandwidthPoint[]
  windowMs: number
}

/** Live in/out against capacity, next to the rolling traffic chart. */
export function BandwidthBoard({
  rx,
  tx,
  capacityMbps,
  warnAt,
  points,
  windowMs,
}: BandwidthBoardProps) {
  const { t } = useTranslation('tv')
  const capacityBps = capacityMbps && capacityMbps > 0 ? capacityMbps * 1_000_000 : null
  return (
    <TvPanel className="flex-1 gap-[1rem]">
      <TvLabel>
        <Activity aria-hidden />
        {t('bandwidth.title')}
      </TvLabel>
      <div className="flex min-h-0 flex-1 flex-col gap-[1.6rem] md:flex-row md:items-center">
        <div className="flex shrink-0 flex-wrap justify-center gap-[1.4rem]">
          <TvGauge direction="in" bps={rx} capacityMbps={capacityMbps} warnAt={warnAt} />
          <TvGauge direction="out" bps={tx} capacityMbps={capacityMbps} warnAt={warnAt} />
        </div>
        <div className="flex min-h-[12rem] min-w-0 flex-1 self-stretch">
          <TrafficChart points={points} capacityBps={capacityBps} windowMs={windowMs} />
        </div>
      </div>
    </TvPanel>
  )
}
