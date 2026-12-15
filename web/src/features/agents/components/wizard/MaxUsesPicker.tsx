import { useTranslation } from 'react-i18next'

import { NumberInput } from '@/components/forms/NumberInput'
import { cn } from '@/lib/cn'

import { LIMITS } from '../../lib/wizard'

const PRESETS = [1, 5, 10, 50] as const

export interface MaxUsesPickerProps {
  value: number
  onChange: (value: number) => void
  invalid?: boolean
}

/** Quick presets for common fleet sizes plus a free number (1..1000). */
export function MaxUsesPicker({ value, onChange, invalid }: MaxUsesPickerProps) {
  const { t } = useTranslation('agents')
  return (
    <div className="flex flex-wrap items-center gap-2">
      <div className="flex gap-1" role="group" aria-label={t('wizard.options.presets')}>
        {PRESETS.map((n) => (
          <button
            key={n}
            type="button"
            aria-pressed={value === n}
            onClick={() => onChange(n)}
            className={cn(
              'h-8 min-w-10 rounded-md border px-2.5 numeric text-sm font-medium transition-colors',
              value === n
                ? 'border-accent bg-accent-soft text-accent-ink'
                : 'border-line text-fg-muted hover:border-line-strong hover:text-fg',
            )}
          >
            {n}
          </button>
        ))}
      </div>
      <NumberInput
        value={Number.isNaN(value) ? null : value}
        onChange={(n) => onChange(n ?? Number.NaN)}
        min={LIMITS.maxUses.min}
        max={LIMITS.maxUses.max}
        aria-label={t('wizard.options.maxUsesCustom')}
        aria-invalid={invalid || undefined}
        className="w-24"
      />
    </div>
  )
}
