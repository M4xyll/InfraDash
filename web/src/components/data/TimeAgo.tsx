import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'
import { EMPTY_VALUE, formatDateTime, formatRelative, toDate } from '@/lib/format'
import { useNow } from '@/lib/hooks/useNow'

export interface TimeAgoProps {
  date: string | number | Date | null | undefined
  /** Text when date is null (default "—"; e.g. "Never"). */
  fallback?: string
  className?: string
}

/**
 * "3 minutes ago" or "in 5 hours" (expiries), auto-updating; the exact date is
 * in the tooltip/title. Within 45 s either way it reads "just now", which also
 * absorbs small clock skew between server and browser.
 */
export function TimeAgo({ date, fallback, className }: TimeAgoProps) {
  const { i18n } = useTranslation()
  const now = useNow(15_000)
  const parsed = toDate(date)
  if (!parsed)
    return <span className={cn('text-fg-faint', className)}>{fallback ?? EMPTY_VALUE}</span>
  const locale = i18n.language.startsWith('fr') ? 'fr' : 'en'
  return (
    <time
      dateTime={parsed.toISOString()}
      title={formatDateTime(parsed, locale)}
      className={cn('whitespace-nowrap', className)}
    >
      {formatRelative(parsed, { now: new Date(now), locale })}
    </time>
  )
}
