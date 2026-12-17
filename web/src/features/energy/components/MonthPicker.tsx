import { ChevronLeft, ChevronRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { formatDateFnsLocalized } from '@/components/data/charts/timeFormat'
import { IconButton } from '@/components/ui/IconButton'

import { monthAsLocalDate, shiftMonth } from '../lib/months'

/** Previous / next month around the month shown; no future months. */
export function MonthPicker({
  month,
  latest,
  onChange,
}: {
  /** "YYYY-MM" (UTC). */
  month: string
  /** Last month that may be chosen (the current UTC month). */
  latest: string
  onChange: (month: string) => void
}) {
  const { t } = useTranslation('energy')
  const label = formatDateFnsLocalized(monthAsLocalDate(month), 'LLLL yyyy')
  return (
    <div className="flex items-center gap-1" role="group" aria-label={t('daily.monthPicker')}>
      <IconButton
        size="sm"
        icon={<ChevronLeft />}
        label={t('daily.previousMonth')}
        onClick={() => onChange(shiftMonth(month, -1))}
      />
      <span
        className="min-w-32 text-center text-sm font-medium text-fg capitalize"
        aria-live="polite"
      >
        {label}
      </span>
      <IconButton
        size="sm"
        icon={<ChevronRight />}
        label={t('daily.nextMonth')}
        disabled={month >= latest}
        onClick={() => onChange(shiftMonth(month, 1))}
      />
    </div>
  )
}
