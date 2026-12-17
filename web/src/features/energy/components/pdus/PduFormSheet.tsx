import { PlugZap } from 'lucide-react'
import { useId, useMemo } from 'react'
import { useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { hasStatus } from '@/api/errors'
import type { EnergyPDU } from '@/api/types'
import {
  Form,
  FormError,
  FormLocationPickerField,
  FormNumberField,
  FormSelectField,
  FormTextareaField,
  FormTextField,
  useZodForm,
} from '@/components/forms'
import { Button } from '@/components/ui/Button'
import { Sheet, SheetContent } from '@/components/ui/Sheet'
import { notify } from '@/components/ui/toast'

import { useCreatePdu, useUpdatePdu } from '../../api'
import { useOpenSession } from '../../hooks/useOpenSession'
import {
  buildPduSchema,
  PDU_ERROR_FIELD_MAP,
  PDU_PROFILES,
  pduDefaults,
  toPduRequest,
  type PduFormValues,
} from '../../lib/pduForm'
import { FormSection } from '../FormSection'
import { PduSnmpFields } from './PduSnmpFields'

export interface PduFormSheetProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  pdu: EnergyPDU | null
}

/** Create or edit a PDU (SNMP address, credentials and how outlet power is read). */
export function PduFormSheet({ open, onOpenChange, pdu }: PduFormSheetProps) {
  const session = useOpenSession(open)
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <PduFormContent key={session} pdu={pdu} onDone={() => onOpenChange(false)} />
    </Sheet>
  )
}

function PduFormContent({ pdu, onDone }: { pdu: EnergyPDU | null; onDone: () => void }) {
  const { t } = useTranslation('energy')
  const formId = useId()
  const create = useCreatePdu()
  const update = useUpdatePdu()
  const schema = useMemo(() => buildPduSchema(pdu), [pdu])
  const form = useZodForm(schema, { defaultValues: pduDefaults(pdu) })
  const profile = useWatch({ control: form.control, name: 'profile' })
  const pending = create.isPending || update.isPending

  const submit = async (values: PduFormValues) => {
    try {
      const body = toPduRequest(values, pdu)
      const saved = pdu
        ? await update.mutateAsync({ id: pdu.id, body })
        : await create.mutateAsync(body)
      notify.success(t(pdu ? 'pduForm.updated' : 'pduForm.created', { name: saved.name }))
      onDone()
    } catch (error) {
      // PDU names are unique: point at the field instead of a generic banner.
      if (hasStatus(error, 409)) {
        form.setError(
          'name',
          { type: 'server', message: 'energy:pduForm.nameTaken' },
          { shouldFocus: true },
        )
        return
      }
      throw error
    }
  }

  return (
    <SheetContent
      size="lg"
      icon={<PlugZap />}
      title={pdu ? t('pduForm.editTitle', { name: pdu.name }) : t('pduForm.createTitle')}
      description={pdu ? undefined : t('pduForm.createDescription')}
      footer={
        <>
          <Button variant="ghost" onClick={onDone} disabled={pending}>
            {t('common:actions.cancel')}
          </Button>
          <Button type="submit" form={formId} variant="primary" loading={pending}>
            {pdu ? t('common:actions.save') : t('pduForm.submitCreate')}
          </Button>
        </>
      }
    >
      <Form
        id={formId}
        form={form}
        onSubmit={submit}
        errorOptions={{ fieldMap: PDU_ERROR_FIELD_MAP }}
        className="gap-6"
      >
        <FormError />
        <FormSection title={t('pduForm.sections.pdu')}>
          <div className="grid gap-4 sm:grid-cols-2">
            <FormTextField<PduFormValues>
              name="name"
              label={t('pduForm.name')}
              required
              autoComplete="off"
              placeholder="pdu-a1"
            />
            <FormLocationPickerField<PduFormValues>
              name="location_id"
              label={t('pduForm.location')}
              selected={pdu?.location ?? null}
            />
            <FormTextField<PduFormValues>
              name="host"
              label={t('pduForm.host')}
              description={t('pduForm.hostHint')}
              required
              autoComplete="off"
              spellCheck={false}
              placeholder="10.0.20.5"
              mono
            />
            <FormNumberField<PduFormValues>
              name="port"
              label={t('pduForm.port')}
              required
              min={1}
              max={65535}
            />
          </div>
        </FormSection>
        <FormSection title={t('pduForm.sections.snmp')}>
          <PduSnmpFields pdu={pdu} />
        </FormSection>
        <FormSection
          title={t('pduForm.sections.reading')}
          description={t('pduForm.readingDescription')}
        >
          <FormSelectField<PduFormValues>
            name="profile"
            label={t('pduForm.profile')}
            options={PDU_PROFILES.map((p) => ({
              value: p,
              label: t(`profiles.${p}.label`),
              textValue: t(`profiles.${p}.label`),
              description: t(`profiles.${p}.description`),
            }))}
          />
          {profile === 'custom' ? (
            <FormTextField<PduFormValues>
              name="oid_template"
              label={t('pduForm.oidTemplate')}
              description={t('pduForm.oidTemplateHint')}
              required
              autoComplete="off"
              spellCheck={false}
              placeholder="1.3.6.1.4.1.318.1.1.26.9.4.3.1.7.{outlet}"
              mono
            />
          ) : null}
          <FormNumberField<PduFormValues>
            name="multiplier"
            label={t('pduForm.multiplier')}
            description={t('pduForm.multiplierHint')}
            required
            decimal
            className="sm:max-w-[calc(50%-0.5rem)]"
          />
        </FormSection>
        <FormTextareaField<PduFormValues> name="notes" label={t('pduForm.notes')} rows={3} />
      </Form>
    </SheetContent>
  )
}
