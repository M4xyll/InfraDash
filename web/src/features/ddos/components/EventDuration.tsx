import type { DDoSEvent } from '@/api/types'
import { formatDuration } from '@/lib/format'
import { useNow } from '@/lib/hooks/useNow'

import { eventDurationSeconds } from '../lib/details'

/** Duration of an event; ongoing ones tick every second (only they subscribe to the clock). */
export function EventDuration({
  event,
}: {
  event: Pick<DDoSEvent, 'status' | 'started_at' | 'ended_at' | 'duration_seconds'>
}) {
  if (event.status === 'active') return <LiveDuration event={event} />
  return <span className="numeric whitespace-nowrap">{formatDuration(event.duration_seconds)}</span>
}

function LiveDuration({
  event,
}: {
  event: Pick<DDoSEvent, 'status' | 'started_at' | 'ended_at' | 'duration_seconds'>
}) {
  const now = useNow(1_000)
  return (
    <span className="numeric font-medium whitespace-nowrap text-down">
      {formatDuration(eventDurationSeconds(event, now), { parts: 3 })}
    </span>
  )
}
