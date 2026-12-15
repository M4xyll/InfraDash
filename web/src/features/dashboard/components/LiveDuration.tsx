import { cn } from '@/lib/cn'
import { EMPTY_VALUE, formatDateTime, formatDuration } from '@/lib/format'
import { useNow } from '@/lib/hooks/useNow'

import { secondsSince } from '../lib/fleet'

export interface LiveDurationProps {
  since: string | null | undefined
  /** Units shown (default 2: "3h 12m", "4m 05s"). */
  parts?: number
  className?: string
}

/** Time elapsed since `since`, ticking every second; the exact start is in the title. */
export function LiveDuration({ since, parts = 2, className }: LiveDurationProps) {
  const now = useNow(1_000)
  if (!since) return <span className={cn('text-fg-faint', className)}>{EMPTY_VALUE}</span>
  return (
    <time dateTime={since} title={formatDateTime(since)} className={cn('numeric', className)}>
      {formatDuration(secondsSince(since, now), { parts })}
    </time>
  )
}
