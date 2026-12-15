import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { FormNumberField } from '@/components/forms/FormNumberField'
import { formatNumber } from '@/lib/format'

import {
  SETTINGS_DEFAULTS,
  SETTINGS_RANGES,
  type RangedSetting,
  type SettingsFormInput,
} from '../lib/schema'

export interface RangedNumberFieldProps {
  setting: RangedSetting
  label: ReactNode
  /** Unit shown inside the field and in the range hint ("hours", "%"). */
  unit: string
  /** Live interpretation of the value ("≈ 2 days"). */
  hint?: ReactNode
  className?: string
}

/** Integer setting with its unit, server range and default in the description. */
export function RangedNumberField({
  setting,
  label,
  unit,
  hint,
  className,
}: RangedNumberFieldProps) {
  const { t } = useTranslation('settings')
  const { min, max } = SETTINGS_RANGES[setting]
  return (
    <FormNumberField<SettingsFormInput>
      name={setting}
      label={label}
      min={min}
      max={max}
      suffix={unit}
      className={className}
      description={
        <span className="flex flex-col gap-0.5">
          {hint ? <span className="text-fg-muted">{hint}</span> : null}
          <span>
            {t('range', {
              min: formatNumber(min),
              max: formatNumber(max),
              unit,
              def: formatNumber(SETTINGS_DEFAULTS[setting]),
            })}
          </span>
        </span>
      }
    />
  )
}
