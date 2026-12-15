import { Activity, CalendarCheck, Clock, Timer } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { Monitor, MonitorResults, TimeRange } from '@/api/types'
import { StatTile } from '@/components/data/StatTile'
import { TimeAgo } from '@/components/data/TimeAgo'
import { formatDuration, formatPercent } from '@/lib/format'

import { formatLatency, uptimeTone } from '../../lib/format'
import { UptimeValue } from '../UptimeValue'

export interface MonitorStatsProps {
  monitor: Monitor
  results: MonitorResults | undefined
  range: TimeRange
  resultsLoading: boolean
}

/** Headline numbers: uptime and latency over the range, 24 h / 7 d uptime, last check. */
export function MonitorStats({ monitor, results, range, resultsLoading }: MonitorStatsProps) {
  const { t } = useTranslation('monitoring')
  const rangeLabel = t(`common:timeRange.long.${range}`)
  const tone = uptimeTone(results?.uptime_pct)
  return (
    <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <StatTile
        label={t('detail.uptime')}
        value={formatPercent(results?.uptime_pct, { decimals: 2 })}
        hint={rangeLabel}
        icon={<Activity />}
        tone={tone}
        loading={resultsLoading && !results}
      />
      <StatTile
        label={t('detail.avgLatency')}
        value={formatLatency(results?.avg_latency_ms)}
        hint={rangeLabel}
        icon={<Timer />}
        loading={resultsLoading && !results}
      />
      <StatTile
        label={t('detail.uptimeShort')}
        value={<UptimeValue value={monitor.uptime_24h} />}
        hint={
          <span className="inline-flex items-center gap-1">
            {t('detail.uptime7d')} <UptimeValue value={monitor.uptime_7d} className="font-medium" />
          </span>
        }
        icon={<CalendarCheck />}
      />
      <StatTile
        label={t('detail.lastCheck')}
        value={
          <TimeAgo
            date={monitor.last_checked_at}
            fallback={t('table.never')}
            className="text-[1.35rem]"
          />
        }
        hint={
          monitor.consecutive_failures > 0
            ? t('detail.failures', {
                count: monitor.consecutive_failures,
                threshold: monitor.failure_threshold,
              })
            : t('detail.every', { interval: formatDuration(monitor.interval_seconds) })
        }
        icon={<Clock />}
        tone={monitor.consecutive_failures > 0 ? 'down' : 'neutral'}
      />
    </div>
  )
}
