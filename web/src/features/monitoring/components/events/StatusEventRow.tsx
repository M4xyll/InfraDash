import { Activity } from 'lucide-react'
import { memo } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { StatusEvent } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import { TimeAgo } from '@/components/data/TimeAgo'
import { cn } from '@/lib/cn'
import { formatTime } from '@/lib/format'
import { statusTone, TONE_CLASSES } from '@/lib/status'

import { StatusTransition } from './StatusTransition'

export interface StatusEventRowProps {
  event: StatusEvent
  /** Hide the monitor link (already on the monitor page). */
  hideMonitor?: boolean
  /** Time format: clock time in a day-grouped timeline, relative otherwise. */
  time?: 'clock' | 'relative'
}

/** One transition: time, subject (asset / monitor), from → to, reason. */
export const StatusEventRow = memo(function StatusEventRow({
  event,
  hideMonitor,
  time = 'clock',
}: StatusEventRowProps) {
  const { t } = useTranslation('monitoring')
  const kind = event.monitor ? 'monitor' : 'asset'
  const tone = statusTone(kind, event.to_status)
  return (
    <li className="relative flex gap-3 py-2.5 pr-2 pl-5">
      {/* Timeline rail and node; the node takes the colour of the new status. */}
      <span aria-hidden className="absolute top-0 bottom-0 left-[5px] w-px bg-line-subtle" />
      <span
        aria-hidden
        className={cn(
          'absolute top-[1.05rem] left-[2px] size-[7px] rounded-full ring-2 ring-surface-1',
          tone === 'neutral' ? 'bg-fg-faint' : TONE_CLASSES[tone].solid,
        )}
      />
      <div className="flex min-w-0 flex-1 flex-col gap-1 sm:flex-row sm:items-start sm:gap-4">
        <span className="w-16 shrink-0 pt-0.5 text-xs text-fg-subtle">
          {time === 'clock' ? (
            <time dateTime={event.occurred_at} className="numeric">
              {formatTime(event.occurred_at)}
            </time>
          ) : (
            <TimeAgo date={event.occurred_at} />
          )}
        </span>
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <div className="flex min-w-0 flex-wrap items-center gap-x-2.5 gap-y-1">
            {event.monitor && !hideMonitor ? (
              <Link
                to={`/monitoring/${event.monitor.id}`}
                className="inline-flex min-w-0 items-center gap-1.5 text-sm font-medium text-fg underline-offset-2 hover:text-accent-ink hover:underline"
              >
                <Activity className="size-3.5 shrink-0 text-fg-subtle" aria-hidden />
                <span className="truncate">{event.monitor.name}</span>
              </Link>
            ) : null}
            {event.asset ? (
              <AssetLink asset={event.asset} status={false} className="text-sm" />
            ) : null}
            <StatusTransition from={event.from_status} to={event.to_status} kind={kind} />
          </div>
          {event.reason ? (
            <p className="text-xs break-words text-fg-subtle">{event.reason}</p>
          ) : (
            <p className="sr-only">{t('events.noReason')}</p>
          )}
        </div>
      </div>
    </li>
  )
})
