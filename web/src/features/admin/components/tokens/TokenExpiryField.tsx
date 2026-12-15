import { CalendarClock, TriangleAlert } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { useFormContext, useWatch } from 'react-hook-form'

import { FormNumberField } from '@/components/forms/FormNumberField'
import { FormSelectField } from '@/components/forms/FormSelectField'
import type { SelectOption } from '@/components/ui/Select'
import { formatDate } from '@/lib/format'
import { useNow } from '@/lib/hooks/useNow'

import type { TokenValues } from '../../lib/schemas'
import {
  EXPIRY_LIMITS,
  EXPIRY_PRESETS,
  expiresInDays,
  expiryDate,
  type ExpiryPreset,
} from '../../lib/tokens'

/** Expiry preset (+ custom number of days) with a live "expires on" preview. */
export function TokenExpiryField() {
  const { t } = useTranslation('admin')
  const { control } = useFormContext<TokenValues>()
  const [preset, customDays] = useWatch({ control, name: ['expiry', 'custom_days'] })
  const now = useNow(60_000)
  const options = useMemo<SelectOption<ExpiryPreset>[]>(
    () => EXPIRY_PRESETS.map((p) => ({ value: p, label: t(`tokens.expiry.presets.${p}`) })),
    [t],
  )
  const days = expiresInDays(preset, customDays ?? null)
  const date = expiryDate(days, now)
  const validCustom =
    preset !== 'custom' || (days !== null && days >= EXPIRY_LIMITS.min && days <= EXPIRY_LIMITS.max)

  return (
    <div className="flex flex-col gap-2">
      <div className="grid gap-4 sm:grid-cols-2">
        <FormSelectField<TokenValues, ExpiryPreset>
          name="expiry"
          label={t('tokens.form.expiry')}
          options={options}
        />
        {preset === 'custom' ? (
          <FormNumberField<TokenValues>
            name="custom_days"
            label={t('tokens.form.customDays')}
            min={EXPIRY_LIMITS.min}
            max={EXPIRY_LIMITS.max}
            suffix={t('tokens.expiry.daysUnit')}
            required
          />
        ) : null}
      </div>
      {preset === 'never' ? (
        <p className="flex items-start gap-1.5 text-xs text-degraded">
          <TriangleAlert className="mt-px size-3.5 shrink-0" aria-hidden />
          {t('tokens.expiry.neverWarning')}
        </p>
      ) : date && validCustom ? (
        <p className="flex items-center gap-1.5 text-xs text-fg-subtle">
          <CalendarClock className="size-3.5 shrink-0" aria-hidden />
          {t('tokens.expiry.preview', { date: formatDate(date) })}
        </p>
      ) : null}
    </div>
  )
}
