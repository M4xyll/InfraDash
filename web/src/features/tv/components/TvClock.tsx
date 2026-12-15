import { format } from 'date-fns'
import { useTranslation } from 'react-i18next'

import { formatTime, getDateFnsLocale } from '@/lib/format'
import { useNow } from '@/lib/hooks/useNow'

/** Wall clock: hours and minutes large, seconds quiet, full date underneath. */
export function TvClock() {
  const { i18n } = useTranslation()
  const now = useNow(1_000)
  const locale = i18n.language.startsWith('fr') ? 'fr' : 'en'
  const time = formatTime(now, locale)
  const date = format(now, 'EEEE d MMMM', { locale: getDateFnsLocale(locale) })
  return (
    <div className="flex flex-col items-end leading-none">
      <time
        dateTime={new Date(now).toISOString()}
        className="font-mono numeric tracking-tight text-fg"
      >
        <span className="text-[3.1rem]">{time.slice(0, 5)}</span>
        <span className="ml-[0.2rem] text-[1.6rem] text-fg-subtle">{time.slice(5)}</span>
      </time>
      <span className="mt-[0.45rem] text-[1.15rem] text-fg-muted first-letter:uppercase">
        {date}
      </span>
    </div>
  )
}
