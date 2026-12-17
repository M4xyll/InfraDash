import { createElement, useId, useMemo } from 'react'
import { useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { PlugZap } from 'lucide-react'

import type { EnergySource } from '@/api/types'
import {
  Form,
  FormError,
  FormNumberField,
  FormRadioGroupField,
  FormSwitchField,
  useZodForm,
} from '@/components/forms'
import { Button } from '@/components/ui/Button'
import { Sheet, SheetContent } from '@/components/ui/Sheet'
import { notify } from '@/components/ui/toast'

import { useEnergyPdus, useSaveSource } from '../../api'
import { useOpenSession } from '../../hooks/useOpenSession'
import {
  buildSourceSchema,
  SOURCE_ERROR_FIELD_MAP,
  SOURCE_LIMITS,
  SOURCE_TYPES,
  sourceDefaults,
  toSourceRequest,
  type SourceFormValues,
} from '../../lib/sourceForm'
import { SOURCE_TYPE_ICONS } from '../../lib/sourceTypes'
import { FormSection } from '../FormSection'
import { IpmiFields, RedfishFields } from './BmcFields'
import { PduOutletsField } from './PduOutletsField'

export interface SourceFormSheetProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  assetId: string
  assetName: string
  /** Current source (null: configure one). */
  source: EnergySource | null
}

/** Configure or edit the power source of a server (PUT: a full replace). */
export function SourceFormSheet({ open, onOpenChange, ...props }: SourceFormSheetProps) {
  const session = useOpenSession(open)
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SourceFormContent key={session} {...props} onDone={() => onOpenChange(false)} />
    </Sheet>
  )
}

function SourceFormContent({
  assetId,
  assetName,
  source,
  onDone,
}: Omit<SourceFormSheetProps, 'open' | 'onOpenChange'> & { onDone: () => void }) {
  const { t } = useTranslation('energy')
  const formId = useId()
  const save = useSaveSource(assetId)
  const schema = useMemo(() => buildSourceSchema(source), [source])
  const form = useZodForm(schema, { defaultValues: sourceDefaults(source) })
  const type = useWatch({ control: form.control, name: 'type' })
  const pdus = useEnergyPdus({ enabled: type === 'pdu' })

  const submit = async (values: SourceFormValues) => {
    await save.mutateAsync(toSourceRequest(values, source))
    notify.success(t(source ? 'sourceForm.updated' : 'sourceForm.created', { name: assetName }))
    onDone()
  }

  return (
    <SheetContent
      size="lg"
      icon={<PlugZap />}
      title={source ? t('sourceForm.editTitle') : t('sourceForm.createTitle')}
      description={t('sourceForm.description', { name: assetName })}
      footer={
        <>
          <Button variant="ghost" onClick={onDone} disabled={save.isPending}>
            {t('common:actions.cancel')}
          </Button>
          <Button type="submit" form={formId} variant="primary" loading={save.isPending}>
            {t('common:actions.save')}
          </Button>
        </>
      }
    >
      <Form
        id={formId}
        form={form}
        onSubmit={submit}
        errorOptions={{ fieldMap: SOURCE_ERROR_FIELD_MAP }}
        className="gap-6"
      >
        <FormError />
        <FormSection title={t('sourceForm.sections.type')}>
          <FormRadioGroupField<SourceFormValues>
            name="type"
            label={t('sourceForm.type')}
            variant="cards"
            options={SOURCE_TYPES.map((value) => ({
              value,
              label: t(`sourceTypes.${value}.label`),
              description: t(`sourceTypes.${value}.description`),
              icon: createElement(SOURCE_TYPE_ICONS[value], { 'aria-hidden': true }),
            }))}
          />
          {source && source.type !== type && source.secret_fields_set.length > 0 ? (
            <p className="text-xs text-degraded">{t('sourceForm.typeSwitchNote')}</p>
          ) : null}
        </FormSection>

        <FormSection title={t(`sourceForm.sections.${type}`)}>
          {type === 'redfish' ? <RedfishFields source={source} /> : null}
          {type === 'ipmi' ? <IpmiFields source={source} /> : null}
          {type === 'pdu' ? <PduOutletsField pdus={pdus.data} /> : null}
          {type === 'manual' ? (
            <FormNumberField<SourceFormValues>
              name="config.watts"
              label={t('sourceForm.watts')}
              description={t('sourceForm.wattsHint')}
              required
              decimal
              min={0}
              max={SOURCE_LIMITS.maxWatts}
              suffix="W"
              className="sm:max-w-[calc(50%-0.5rem)]"
            />
          ) : null}
        </FormSection>

        <FormSection title={t('sourceForm.sections.polling')}>
          <div className="rounded-md border border-line-subtle bg-surface-2/40 px-3 py-2.5">
            <FormSwitchField<SourceFormValues>
              name="enabled"
              label={t('sourceForm.enabled')}
              description={t('sourceForm.enabledHint')}
            />
          </div>
          <FormNumberField<SourceFormValues>
            name="poll_interval_seconds"
            label={t('sourceForm.interval')}
            description={t('sourceForm.intervalHint')}
            required
            min={SOURCE_LIMITS.pollMin}
            max={SOURCE_LIMITS.pollMax}
            suffix="s"
            className="sm:max-w-[calc(50%-0.5rem)]"
          />
        </FormSection>
      </Form>
    </SheetContent>
  )
}
