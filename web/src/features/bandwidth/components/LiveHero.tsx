import { Radio } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { BandwidthSummary } from '@/api/types'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { useBandwidthTotal } from '@/lib/realtime'

import { useBandwidthHistory } from '../api'
import { useRollingBandwidth } from '../hooks/useRollingBandwidth'
import { DirectionGauge } from './DirectionGauge'
import { LiveIndicator } from './LiveIndicator'
import { RollingChart } from './RollingChart'

export interface LiveHeroProps {
  summary: BandwidthSummary | undefined
  summaryLoading: boolean
  warnAt: number
}

/**
 * Fleet traffic right now: inbound and outbound against the capacity, and
 * a rolling 10-minute chart seeded from the last hour of history.
 */
export function LiveHero({ summary, summaryLoading, warnAt }: LiveHeroProps) {
  const { t } = useTranslation('bandwidth')
  const live = useBandwidthTotal()
  const seed = useBandwidthHistory(null, '1h')
  const points = useRollingBandwidth(live, seed.data?.points)
  // The summary seeds the first render; live values replace it every 5 s.
  const total = live ?? summary?.total ?? null
  const updatedAt = live?.ts ?? summary?.ts
  const loading = !live && summaryLoading
  return (
    <Card>
      <CardHeader
        icon={<Radio />}
        title={t('live.title')}
        description={t('live.description')}
        actions={<LiveIndicator updatedAt={updatedAt} />}
      />
      <CardBody className="grid gap-6 lg:grid-cols-[minmax(0,5fr)_minmax(0,7fr)] lg:items-center">
        <div className="grid gap-5 sm:grid-cols-2 lg:grid-cols-1">
          <DirectionGauge
            direction="rx"
            bps={total?.rx_bps}
            capacityMbps={total?.capacity_mbps}
            warnAt={warnAt}
            loading={loading}
          />
          <DirectionGauge
            direction="tx"
            bps={total?.tx_bps}
            capacityMbps={total?.capacity_mbps}
            warnAt={warnAt}
            loading={loading}
          />
        </div>
        <div className="min-w-0">
          <RollingChart
            points={points}
            capacityMbps={total?.capacity_mbps}
            loading={seed.isPending && !live}
          />
        </div>
      </CardBody>
    </Card>
  )
}
