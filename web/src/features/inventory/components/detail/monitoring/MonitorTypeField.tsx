import { useController, useFormContext } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import type { Asset, MonitorType } from '@/api/types'
import { Field } from '@/components/ui/Field'
import { Select } from '@/components/ui/Select'

import { targetForType, type QuickMonitorInput } from '../../../lib/monitorForm'

const TYPES: readonly MonitorType[] = ['icmp', 'tcp', 'http']

/**
 * Check type. Switching type rewrites the target only while it still holds
 * the previous suggestion, so a typed target is never lost.
 */
export function MonitorTypeField({ asset }: { asset: Pick<Asset, 'primary_ip' | 'hostname'> }) {
  const { t } = useTranslation('inventory')
  const { control, getValues, setValue } = useFormContext<QuickMonitorInput>()
  const { field } = useController({ control, name: 'type' })
  return (
    <Field label={t('monitoring.type')}>
      <Select<MonitorType>
        name={field.name}
        value={field.value}
        onBlur={field.onBlur}
        options={TYPES.map((type) => ({
          value: type,
          label: t(`monitoring.types.${type}`),
          description: t(`monitoring.typeHints.${type}`),
        }))}
        onValueChange={(next) => {
          const target = getValues('target')
          if (!target || target === targetForType(field.value, asset)) {
            setValue('target', targetForType(next, asset), { shouldValidate: false })
          }
          field.onChange(next)
        }}
      />
    </Field>
  )
}
