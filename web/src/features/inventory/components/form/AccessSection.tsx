import { useFormContext, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { FormNumberField } from '@/components/forms/FormNumberField'
import { FormTextField } from '@/components/forms/FormTextField'

import type { AssetFormInput } from '../../lib/assetSchema'
import { CURRENCIES } from '../../lib/kinds'

import { FormSection } from './FormSection'
import { OptionalSelectField } from './OptionalSelectField'

/** Provider, uplink capacity, management link and monthly cost. */
export function AccessSection() {
  const { t } = useTranslation('inventory')
  const { control } = useFormContext<AssetFormInput>()
  const kind = useWatch({ control, name: 'kind' })
  return (
    <FormSection title={t('form.sections.access')}>
      <FormTextField<AssetFormInput>
        name="provider"
        label={t('form.provider')}
        autoComplete="off"
        placeholder={t('form.placeholders.provider')}
      />
      {kind !== 'container' ? (
        <FormNumberField<AssetFormInput>
          name="bandwidth_capacity_mbps"
          label={t('form.bandwidth')}
          description={t('form.bandwidthHint')}
          min={0}
          suffix="Mbps"
        />
      ) : null}
      <FormTextField<AssetFormInput>
        name="management_url"
        label={t('form.managementUrl')}
        description={t('form.managementUrlHint')}
        type="url"
        mono
        autoComplete="off"
        spellCheck={false}
        placeholder="https://"
        className="sm:col-span-2"
      />
      <FormNumberField<AssetFormInput>
        name="monthly_cost"
        label={t('form.monthlyCost')}
        decimal
        min={0}
        placeholder="0.00"
      />
      <OptionalSelectField
        name="currency"
        label={t('form.currency')}
        noneLabel={t('form.none')}
        options={CURRENCIES.map((c) => ({ value: c, label: c }))}
      />
    </FormSection>
  )
}
