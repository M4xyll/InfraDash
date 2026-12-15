import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { StatusEvent } from '@/api/types'
import { formatDate, formatNumber } from '@/lib/format'
import { useNow } from '@/lib/hooks/useNow'

import { groupByDay, relativeDay } from '../../lib/groupByDay'
import { StatusEventRow } from './StatusEventRow'

/** Status events grouped by local day, newest first, with sticky day headings. */
export function EventsTimeline({ events }: { events: readonly StatusEvent[] }) {
  const { t } = useTranslation('monitoring')
  const now = useNow(60_000)
  const groups = useMemo(() => groupByDay(events, (e) => e.occurred_at), [events])
  return (
    <div className="flex flex-col gap-2">
      {groups.map((group) => {
        const relative = relativeDay(group.day, now)
        // Noon avoids DST edge cases when turning the local day back into a date.
        const date = new Date(`${group.day}T12:00:00`)
        const headingId = `day-${group.day}`
        return (
          <section key={group.day} aria-labelledby={headingId} className="panel">
            <h3
              id={headingId}
              className="sticky top-(--topbar-height) z-raised flex items-baseline justify-between gap-3 rounded-t-[inherit] border-b border-line-subtle bg-surface-2/90 px-4 py-2 backdrop-blur-sm"
            >
              <span className="text-sm font-semibold text-fg">
                {relative ? t(`events.${relative}`) : formatDate(date)}
              </span>
              <span className="text-xs text-fg-subtle">
                {relative ? `${formatDate(date)} · ` : ''}
                {t('events.count', {
                  count: group.items.length,
                  formatted: formatNumber(group.items.length),
                })}
              </span>
            </h3>
            <ul className="px-4 py-1">
              {group.items.map((event) => (
                <StatusEventRow key={event.id} event={event} />
              ))}
            </ul>
          </section>
        )
      })}
    </div>
  )
}
