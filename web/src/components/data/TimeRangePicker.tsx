import { ToggleGroup } from 'radix-ui'
import { useTranslation } from 'react-i18next'

import type { TimeRange } from '@/api/types'
import { cn } from '@/lib/cn'
import { TIME_RANGES } from '@/lib/timeRange'

export interface TimeRangePickerProps {
  value: TimeRange
  onChange: (range: TimeRange) => void
  /** Subset of ranges to offer (default all). */
  ranges?: readonly TimeRange[]
  size?: 'sm' | 'md'
  className?: string
}

/** Segmented control for metrics time ranges (1h/6h/24h/7d/30d). */
export function TimeRangePicker({
  value,
  onChange,
  ranges = TIME_RANGES,
  size = 'md',
  className,
}: TimeRangePickerProps) {
  const { t } = useTranslation()
  return (
    <ToggleGroup.Root
      type="single"
      value={value}
      onValueChange={(v) => {
        if (v) onChange(v as TimeRange)
      }}
      aria-label={t('common:timeRange.label')}
      className={cn(
        'inline-flex items-center rounded-md border border-line bg-surface-inset p-0.5',
        className,
      )}
    >
      {ranges.map((range) => (
        <ToggleGroup.Item
          key={range}
          value={range}
          aria-label={t(`common:timeRange.long.${range}`)}
          className={cn(
            'rounded-sm px-2 numeric font-medium text-fg-subtle transition-colors duration-150 hover:text-fg',
            'data-[state=on]:bg-surface-3 data-[state=on]:text-fg data-[state=on]:shadow-sm',
            size === 'sm' ? 'h-6 text-2xs' : 'h-7 text-xs',
          )}
        >
          {t(`common:timeRange.short.${range}`)}
        </ToggleGroup.Item>
      ))}
    </ToggleGroup.Root>
  )
}
