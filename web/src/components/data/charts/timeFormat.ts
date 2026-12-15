import { format } from 'date-fns'

import { getDateFnsLocale, toDate } from '@/lib/format'

/** Formats a timestamp with a date-fns pattern in the current locale ('' when invalid). */
export function formatDateFnsLocalized(value: string | number | Date, pattern: string): string {
  const date = toDate(value)
  return date ? format(date, pattern, { locale: getDateFnsLocale() }) : ''
}
