import { ChartColumn } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { DDoSSummary } from '@/api/types'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { formatBitrate } from '@/lib/format'
import { useNow } from '@/lib/hooks/useNow'

import { fillTimeline, timelineTotals } from '../lib/timeline'
import { TimelineChart } from './TimelineChart'

/** Last 30 days: attacks per day and the daily peak. */
export function TimelineCard({
  summary,
  loading,
}: {
  summary: DDoSSummary | undefined
  loading: boolean
}) {
  const { t } = useTranslation('ddos')
  const now = useNow(60 * 60_000)
  const days = useMemo(() => fillTimeline(summary?.timeline ?? [], now), [summary, now])
  const totals = timelineTotals(days)
  return (
    <Card className="h-full">
      <CardHeader
        icon={<ChartColumn />}
        title={t('timeline.title')}
        description={
          !summary
            ? t('timeline.description')
            : totals.attacks === 0
              ? t('timeline.none')
              : t(totals.peak === null ? 'timeline.summaryNoPeak' : 'timeline.summary', {
                  // Two independent plurals: each count picks its own form.
                  attacks: t('timeline.attackCount', { count: totals.attacks }),
                  days: t('timeline.dayCount', { count: totals.activeDays }),
                  peak: formatBitrate(totals.peak, { decimals: 1 }),
                })
        }
      />
      <CardBody>
        <TimelineChart days={days} loading={loading && !summary} />
      </CardBody>
    </Card>
  )
}
