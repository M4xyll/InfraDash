import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'
import { formatDuration } from '@/lib/format'
import { useRealtimeStatus } from '@/lib/realtime'

/** Overview older than this (two missed 30 s refreshes and some slack) reads as stale. */
const STALE_AFTER_S = 90

/** "Live · updated 12s ago", or why the numbers may be behind. */
export function DataFreshness({ updatedAt, now }: { updatedAt: number; now: number }) {
  const { t } = useTranslation('dashboard')
  const socket = useRealtimeStatus()
  if (updatedAt <= 0) return null
  const age = Math.max(0, Math.round((now - updatedAt) / 1000))
  const stale = age > STALE_AFTER_S
  const live = socket === 'open'
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1.5 numeric text-2xs',
        stale ? 'font-medium text-degraded' : 'text-fg-subtle',
      )}
    >
      <span
        aria-hidden
        className={cn(
          'size-1.5 rounded-full',
          stale ? 'bg-degraded-solid' : live ? 'bg-up-solid' : 'bg-unknown-solid',
        )}
      />
      {t(live ? 'header.freshLive' : 'header.fresh', {
        value: formatDuration(age, { parts: 1 }),
      })}
    </span>
  )
}
