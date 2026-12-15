import { useImperativeHandle, useMemo, type Ref } from 'react'
import { useController } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import type { NotificationChannel, NotificationType } from '@/api/types'
import { fieldErrorMessage } from '@/components/forms/fieldError'
import { Form } from '@/components/forms/Form'
import { FormError } from '@/components/forms/FormError'
import { FormSwitchField } from '@/components/forms/FormSwitchField'
import { FormTextField } from '@/components/forms/FormTextField'
import { useZodForm } from '@/components/forms/useZodForm'
import { SchemaFormFields } from '@/features/integrations/components/schema-form/SchemaFormFields'

import {
  buildChannelDefaults,
  buildChannelSchema,
  channelContext,
  channelErrorFieldMap,
  type ChannelCarry,
  type ChannelFormValues,
} from '../lib/channelForm'
import { channelFields } from '../lib/channelTypes'

import { EventPicker } from './EventPicker'

/** Lets the sheet read the shared values before switching type. */
export interface ChannelFormHandle {
  carry: () => ChannelCarry
}

export interface ChannelFormProps {
  id: string
  type: NotificationType
  channel: NotificationChannel | null
  carry?: ChannelCarry
  disabled?: boolean
  onSubmit: (values: ChannelFormValues) => Promise<void>
  ref?: Ref<ChannelFormHandle>
}

/**
 * Channel settings for one type. Mount with `key={type}`: the schema is
 * fixed per mount, and `carry` restores the shared values after a switch.
 */
export function ChannelForm({
  id,
  type,
  channel,
  carry,
  disabled,
  onSubmit,
  ref,
}: ChannelFormProps) {
  const { t, i18n } = useTranslation('notifications')
  const ctx = useMemo(() => channelContext(channel), [channel])
  const schema = useMemo(() => buildChannelSchema(type, ctx), [type, ctx])
  const fieldMap = useMemo(() => channelErrorFieldMap(type), [type])
  const fields = useMemo(
    () => channelFields(type, (key) => (i18n.exists(key) ? t(key) : undefined)),
    [type, t, i18n],
  )
  const form = useZodForm(schema, { defaultValues: buildChannelDefaults(type, channel, carry) })
  const events = useController({ control: form.control, name: 'events' })

  useImperativeHandle(
    ref,
    () => ({
      carry: () => {
        const v = form.getValues()
        return { name: v.name, enabled: v.enabled, events: v.events }
      },
    }),
    [form],
  )

  const eventsError = fieldErrorMessage(events.fieldState.error)
  return (
    <Form id={id} form={form} onSubmit={onSubmit} errorOptions={{ fieldMap }}>
      <FormError />
      <fieldset disabled={disabled} className="flex flex-col gap-4">
        <legend className="sr-only">{t('form.settings')}</legend>
        <FormTextField
          control={form.control}
          name="name"
          label={t('form.name')}
          description={t('form.nameHelp')}
          placeholder={t(`types.${type}.namePlaceholder`)}
          required
          autoComplete="off"
        />
        <SchemaFormFields fields={fields} ctx={ctx} disabled={disabled} />
      </fieldset>

      <section
        aria-labelledby={`${id}-events`}
        className="flex flex-col gap-2 border-t border-line-subtle pt-4"
      >
        <div>
          <h3 id={`${id}-events`} className="text-sm font-medium text-fg">
            {t('form.events')}
            <span aria-hidden className="ml-0.5 text-down">
              *
            </span>
          </h3>
          <p className="text-xs text-fg-subtle">{t('form.eventsHelp')}</p>
        </div>
        <EventPicker
          value={events.field.value}
          onChange={events.field.onChange}
          onBlur={events.field.onBlur}
          disabled={disabled}
          invalid={Boolean(eventsError)}
          errorId={eventsError ? `${id}-events-error` : undefined}
        />
        {eventsError ? (
          <p id={`${id}-events-error`} role="alert" className="text-xs font-medium text-down">
            {eventsError}
          </p>
        ) : null}
      </section>

      <div className="rounded-md border border-line-subtle bg-surface-2/40 px-3 py-2.5">
        <FormSwitchField
          control={form.control}
          name="enabled"
          label={t('form.enabled')}
          description={t('form.enabledHelp')}
          disabled={disabled}
        />
      </div>
    </Form>
  )
}
