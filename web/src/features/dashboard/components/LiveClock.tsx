import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'
import { formatDate, formatTime } from '@/lib/format'
import { useNow } from '@/lib/hooks/useNow'

import { DataFreshness } from './DataFreshness'

/**
 * Local time ticking every second, today's date, and how fresh the data is
 * (the top bar already shows the socket state; this says what it means here).
 */
export function LiveClock({ updatedAt, className }: { updatedAt: number; className?: string }) {
  const { t, i18n } = useTranslation('dashboard')
  const now = useNow(1_000)
  const locale = i18n.language.startsWith('fr') ? 'fr' : 'en'
  return (
    <div className={cn('flex flex-col items-end gap-0.5 leading-tight', className)}>
      <time
        dateTime={new Date(now).toISOString()}
        aria-label={t('header.clock')}
        className="font-mono numeric text-xl tracking-tight text-fg"
      >
        {formatTime(now, locale)}
      </time>
      <span className="text-xs text-fg-subtle">{formatDate(now, locale)}</span>
      <DataFreshness updatedAt={updatedAt} now={now} />
    </div>
  )
}
