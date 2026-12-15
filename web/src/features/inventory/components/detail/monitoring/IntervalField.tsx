import { useController, useFormContext } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { Field } from '@/components/ui/Field'
import { Select } from '@/components/ui/Select'

import { QUICK_INTERVALS, type QuickMonitorInput } from '../../../lib/monitorForm'

/** Check interval among a few sensible presets (stored as seconds). */
export function IntervalField() {
  const { t } = useTranslation('inventory')
  const { control } = useFormContext<QuickMonitorInput>()
  const { field } = useController({ control, name: 'interval_seconds' })
  return (
    <Field label={t('monitoring.interval')}>
      <Select
        name={field.name}
        value={String(field.value)}
        onBlur={field.onBlur}
        onValueChange={(v) => field.onChange(Number(v))}
        options={QUICK_INTERVALS.map((s) => ({
          value: String(s),
          label: t(`monitoring.intervals.${s}`),
        }))}
      />
    </Field>
  )
}
