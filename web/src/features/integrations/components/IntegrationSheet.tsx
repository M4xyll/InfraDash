import { useId, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { Integration, IntegrationType } from '@/api/types'
import { Form } from '@/components/forms/Form'
import { FormError } from '@/components/forms/FormError'
import { FormNumberField } from '@/components/forms/FormNumberField'
import { FormSwitchField } from '@/components/forms/FormSwitchField'
import { FormTextField } from '@/components/forms/FormTextField'
import { useZodForm } from '@/components/forms/useZodForm'
import { Button } from '@/components/ui/Button'
import { SheetClose, SheetContent } from '@/components/ui/Sheet'
import { notify } from '@/components/ui/toast'
import { formatDuration } from '@/lib/format'

import { useCreateIntegration, useUpdateIntegration } from '../api'
import {
  buildCreateIntegrationRequest,
  buildIntegrationDefaults,
  buildIntegrationSchema,
  buildUpdateIntegrationRequest,
  integrationContext,
  integrationErrorFieldMap,
  SYNC_INTERVAL,
  type IntegrationFormValues,
} from '../lib/integrationForm'

import { IntegrationConnectionCheck } from './IntegrationConnectionCheck'
import { IntegrationTypeIcon } from './IntegrationTypeIcon'
import { SchemaFormFields } from './schema-form/SchemaFormFields'
import { WebhookInfo } from './WebhookInfo'

export interface IntegrationSheetBodyProps {
  /** Localised type definition. */
  type: IntegrationType
  integration: Integration | null
  canWrite: boolean
  /** Called after a create; webhook types stay open to show their URL. */
  onCreated: (integration: Integration) => void
  onDone: () => void
}

/**
 * Create/edit form of an integration, generated from the type's fields.
 * Mount it with a `key` per type + integration: the schema is fixed per mount.
 */
export function IntegrationSheetBody({
  type,
  integration,
  canWrite,
  onCreated,
  onDone,
}: IntegrationSheetBodyProps) {
  const { t } = useTranslation('integrations')
  const formId = useId()
  const ctx = useMemo(() => integrationContext(integration), [integration])
  const schema = useMemo(() => buildIntegrationSchema(type, ctx), [type, ctx])
  const fieldMap = useMemo(() => integrationErrorFieldMap(type), [type])
  const form = useZodForm(schema, { defaultValues: buildIntegrationDefaults(type, integration) })
  const create = useCreateIntegration()
  const update = useUpdateIntegration()
  const interval = form.watch('sync_interval_seconds')
  const readOnly = !canWrite

  const submit = async (values: IntegrationFormValues) => {
    if (integration) {
      await update.mutateAsync({
        id: integration.id,
        body: buildUpdateIntegrationRequest(type, integration, values),
      })
      notify.success(t('toast.updated', { name: values.name.trim() }))
      onDone()
      return
    }
    const created = await create.mutateAsync(buildCreateIntegrationRequest(type, values))
    notify.success(
      t('toast.created', { name: created.name }),
      type.supports_webhook ? t('toast.createdWebhook') : undefined,
    )
    onCreated(created)
  }

  return (
    <SheetContent
      size="lg"
      icon={<IntegrationTypeIcon type={type} size="sm" className="border-0 bg-transparent" />}
      title={integration ? integration.name : t('sheet.createTitle', { name: type.name })}
      description={type.description}
      footer={
        <>
          <SheetClose asChild>
            <Button variant="ghost">
              {readOnly ? t('common:actions.close') : t('common:actions.cancel')}
            </Button>
          </SheetClose>
          {canWrite ? (
            <Button
              type="submit"
              form={formId}
              variant="primary"
              loading={form.formState.isSubmitting}
            >
              {integration ? t('common:actions.save') : t('sheet.create')}
            </Button>
          ) : null}
        </>
      }
    >
      <Form id={formId} form={form} onSubmit={submit} errorOptions={{ fieldMap }}>
        <FormError />
        <fieldset disabled={readOnly} className="flex flex-col gap-4">
          <legend className="sr-only">{t('sheet.general')}</legend>
          <FormTextField
            control={form.control}
            name="name"
            label={t('sheet.name')}
            description={t('sheet.nameHelp')}
            required
            autoComplete="off"
          />
          <div className="rounded-md border border-line-subtle bg-surface-2/40 px-3 py-2.5">
            <FormSwitchField
              control={form.control}
              name="enabled"
              label={t('sheet.enabled')}
              description={t('sheet.enabledHelp')}
            />
          </div>
        </fieldset>

        {type.fields.length > 0 ? (
          <fieldset
            disabled={readOnly}
            className="flex flex-col gap-4 border-t border-line-subtle pt-4"
          >
            <legend className="float-left mb-1 w-full text-xs font-semibold tracking-wide text-fg-subtle uppercase">
              {t('sheet.connection')}
            </legend>
            <SchemaFormFields fields={type.fields} ctx={ctx} disabled={readOnly} />
          </fieldset>
        ) : null}

        {type.supports_sync ? (
          <fieldset
            disabled={readOnly}
            className="flex flex-col gap-4 border-t border-line-subtle pt-4"
          >
            <legend className="float-left mb-1 w-full text-xs font-semibold tracking-wide text-fg-subtle uppercase">
              {t('sheet.sync')}
            </legend>
            <FormNumberField
              control={form.control}
              name="sync_interval_seconds"
              label={t('sheet.syncInterval')}
              description={
                typeof interval === 'number' && interval >= SYNC_INTERVAL.min
                  ? t('sheet.syncIntervalHelp', { every: formatDuration(interval) })
                  : t('sheet.syncIntervalRange', {
                      min: SYNC_INTERVAL.min,
                      max: formatDuration(SYNC_INTERVAL.max),
                    })
              }
              suffix={t('sheet.secondsUnit')}
              min={SYNC_INTERVAL.min}
              max={SYNC_INTERVAL.max}
              required
              className="max-w-56"
            />
          </fieldset>
        ) : null}
      </Form>

      <div className="mt-5 flex flex-col gap-4">
        {integration ? (
          <IntegrationConnectionCheck
            integration={integration}
            type={type}
            dirty={form.formState.isDirty}
            canWrite={canWrite}
          />
        ) : null}
        {type.supports_webhook ? <WebhookInfo url={integration?.webhook_url ?? null} /> : null}
      </div>
    </SheetContent>
  )
}
