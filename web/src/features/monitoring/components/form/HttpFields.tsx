import { useFormContext, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { FormSelectField } from '@/components/forms/FormSelectField'
import { FormSwitchField } from '@/components/forms/FormSwitchField'
import { FormTextField } from '@/components/forms/FormTextField'

import { HTTP_METHODS, type MonitorFormValues } from '../../lib/monitorSchema'
import { ExpectedStatusField } from './ExpectedStatusField'
import { FormSection } from './FormSection'

/** Method, accepted status codes, body keyword and TLS verification. */
export function HttpFields() {
  const { t } = useTranslation('monitoring')
  const { control } = useFormContext<MonitorFormValues>()
  const method = useWatch({ control, name: 'http_method' })
  const head = method === 'HEAD'
  return (
    <FormSection title={t('form.sections.http')} description={t('form.sections.httpHint')}>
      <div className="grid gap-4 sm:grid-cols-[9rem_1fr]">
        <FormSelectField<MonitorFormValues>
          name="http_method"
          label={t('form.method')}
          options={HTTP_METHODS.map((m) => ({ value: m, label: m }))}
          required
        />
        <ExpectedStatusField />
      </div>
      <FormTextField<MonitorFormValues>
        name="http_keyword"
        label={t('form.keyword')}
        description={head ? t('form.keywordHead') : t('form.keywordHelp')}
        disabled={head}
        placeholder={t('form.keywordPlaceholder')}
        autoComplete="off"
      />
      <FormSwitchField<MonitorFormValues>
        name="verify_tls"
        label={t('form.verifyTls')}
        description={t('form.verifyTlsHelp')}
      />
    </FormSection>
  )
}
