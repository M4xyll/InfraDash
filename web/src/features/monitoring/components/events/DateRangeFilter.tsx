import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import { FilterChips } from '@/components/data/FilterChips'
import { Input } from '@/components/ui/Input'
import { useNow } from '@/lib/hooks/useNow'

import { daysAgo, isDay, toDay, type DayRange } from '../../lib/dateRange'

/** Presets, in days back from today (0 = today only). */
const PRESETS = [0, 6, 29] as const
type PresetKey = 'today' | '7d' | '30d'
const PRESET_KEYS: Record<(typeof PRESETS)[number], PresetKey> = { 0: 'today', 6: '7d', 29: '30d' }

export interface DateRangeFilterProps {
  value: DayRange
  onChange: (range: DayRange) => void
  className?: string
}

/**
 * Day-granular range: quick presets (today, 7 days, 30 days) plus explicit
 * from / to dates. Used by the status history and the DDoS events.
 */
export function DateRangeFilter({ value, onChange, className }: DateRangeFilterProps) {
  const { t } = useTranslation('monitoring')
  const now = useNow(60_000)
  const fromId = useId()
  const toId = useId()
  const today = toDay(now)
  const preset =
    value.to === null ? (PRESETS.find((days) => value.from === daysAgo(days, now)) ?? null) : null
  // A hand-picked range highlights no chip (not even "Any time").
  const selected: PresetKey | 'custom' | null =
    preset !== null ? PRESET_KEYS[preset] : value.from || value.to ? 'custom' : null

  return (
    <div className={className}>
      <div className="flex flex-wrap items-center gap-2">
        <FilterChips<PresetKey | 'custom'>
          label={t('dateRange.presets')}
          allLabel={t('dateRange.any')}
          value={selected}
          onChange={(key) => {
            const days = PRESETS.find((d) => PRESET_KEYS[d] === key)
            onChange(
              days === undefined
                ? { from: null, to: null }
                : { from: daysAgo(days, now), to: null },
            )
          }}
          options={PRESETS.map((days) => ({
            value: PRESET_KEYS[days],
            label: t(`dateRange.${PRESET_KEYS[days]}`),
          }))}
        />
        <div className="flex items-center gap-1.5">
          <label htmlFor={fromId} className="sr-only">
            {t('dateRange.from')}
          </label>
          <Input
            id={fromId}
            type="date"
            size="sm"
            className="w-36"
            max={value.to ?? today}
            value={value.from ?? ''}
            onChange={(e) =>
              onChange({ ...value, from: isDay(e.target.value) ? e.target.value : null })
            }
          />
          <span aria-hidden className="text-fg-faint">
            –
          </span>
          <label htmlFor={toId} className="sr-only">
            {t('dateRange.to')}
          </label>
          <Input
            id={toId}
            type="date"
            size="sm"
            className="w-36"
            min={value.from ?? undefined}
            max={today}
            value={value.to ?? ''}
            onChange={(e) =>
              onChange({ ...value, to: isDay(e.target.value) ? e.target.value : null })
            }
          />
        </div>
      </div>
    </div>
  )
}
