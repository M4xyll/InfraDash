import { useFormContext, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { FormNumberField } from '@/components/forms/FormNumberField'
import { FormRadioGroupField } from '@/components/forms/FormRadioGroupField'
import { FormTextField } from '@/components/forms/FormTextField'

import { MONITOR_LIMITS, MONITOR_TYPES, type MonitorFormValues } from '../../lib/monitorSchema'
import { MONITOR_TYPE_ICONS } from '../../lib/typeIcons'
import { FormSection } from './FormSection'

/** Check type, name, target and (TCP) port. */
export function TargetFields() {
  const { t } = useTranslation('monitoring')
  const { control } = useFormContext<MonitorFormValues>()
  const type = useWatch({ control, name: 'type' })
  return (
    <FormSection title={t('form.sections.check')}>
      <FormRadioGroupField<MonitorFormValues>
        name="type"
        label={t('form.type')}
        variant="cards"
        orientation="horizontal"
        options={MONITOR_TYPES.map((value) => {
          const Icon = MONITOR_TYPE_ICONS[value]
          return {
            value,
            label: t(`types.${value}.name`),
            description: t(`types.${value}.description`),
            icon: <Icon aria-hidden />,
          }
        })}
      />
      <FormTextField<MonitorFormValues>
        name="name"
        label={t('form.name')}
        placeholder={t('form.namePlaceholder')}
        required
        autoComplete="off"
      />
      <div className={type === 'tcp' ? 'grid gap-4 sm:grid-cols-[1fr_8rem]' : 'grid gap-4'}>
        <FormTextField<MonitorFormValues>
          name="target"
          label={t(type === 'http' ? 'form.targetUrl' : 'form.targetHost')}
          description={t(`form.targetHelp.${type ?? 'http'}`)}
          placeholder={t(`form.targetPlaceholder.${type ?? 'http'}`)}
          required
          mono
          spellCheck={false}
          autoComplete="off"
        />
        {type === 'tcp' ? (
          <FormNumberField<MonitorFormValues>
            name="port"
            label={t('form.port')}
            min={MONITOR_LIMITS.port.min}
            max={MONITOR_LIMITS.port.max}
            placeholder="443"
            required
          />
        ) : null}
      </div>
    </FormSection>
  )
}
