import { HardDriveDownload } from 'lucide-react'
import { createElement, useId } from 'react'
import { useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { hasStatus } from '@/api/errors'
import type { BackupTarget, BackupTargetType } from '@/api/types'
import {
  Form,
  FormAssetPickerField,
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

import { useCreateTarget, useUpdateTarget } from '../api'
import { useOpenSession } from '../hooks/useOpenSession'
import {
  targetDefaults,
  targetSchema,
  toTargetRequest,
  toUpdateTargetRequest,
  type TargetFormInput,
  type TargetFormValues,
} from '../lib/backupSchemas'
import { TARGET_TYPE_ICONS, TARGET_TYPES } from '../lib/targetTypes'
import { FormSection } from './FormSection'
import { TargetCapacityFields } from './TargetCapacityFields'

export interface TargetFormSheetProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  target?: BackupTarget | null
}

/** Create or edit a backup target. */
export function TargetFormSheet({ open, onOpenChange, target }: TargetFormSheetProps) {
  const session = useOpenSession(open)
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <TargetFormContent key={session} target={target ?? null} onDone={() => onOpenChange(false)} />
    </Sheet>
  )
}

function TargetFormContent({
  target,
  onDone,
}: {
  target: BackupTarget | null
  onDone: () => void
}) {
  const { t } = useTranslation('backups')
  const formId = useId()
  const create = useCreateTarget()
  const update = useUpdateTarget()
  const form = useZodForm(targetSchema, { defaultValues: targetDefaults(target) })
  const source = useWatch({ control: form.control, name: 'capacity_source' })
  const pending = create.isPending || update.isPending

  const submit = async (values: TargetFormValues) => {
    try {
      const saved = target
        ? await update.mutateAsync({ id: target.id, body: toUpdateTargetRequest(values, target) })
        : await create.mutateAsync(toTargetRequest(values))
      notify.success(t(target ? 'targetForm.updated' : 'targetForm.created', { name: saved.name }))
      onDone()
    } catch (error) {
      // Names are unique (case-insensitive): point at the field instead of a generic banner.
      if (hasStatus(error, 409)) {
        form.setError(
          'name',
          { type: 'server', message: 'backups:targetForm.errors.nameTaken' },
          { shouldFocus: true },
        )
        return
      }
      throw error
    }
  }

  const typeOptions = TARGET_TYPES.map((type: BackupTargetType) => ({
    value: type,
    label: t(`types.${type}`),
    textValue: t(`types.${type}`),
    icon: createElement(TARGET_TYPE_ICONS[type], { 'aria-hidden': true }),
  }))

  return (
    <SheetContent
      size="lg"
      icon={<HardDriveDownload />}
      title={
        target ? t('targetForm.editTitle', { name: target.name }) : t('targetForm.createTitle')
      }
      description={target ? undefined : t('targetForm.createDescription')}
      footer={
        <>
          <Button variant="ghost" onClick={onDone} disabled={pending}>
            {t('common:actions.cancel')}
          </Button>
          <Button type="submit" form={formId} variant="primary" loading={pending}>
            {target ? t('targetForm.submitEdit') : t('targetForm.submitCreate')}
          </Button>
        </>
      }
    >
      <Form id={formId} form={form} onSubmit={submit} className="gap-6">
        <FormError />
        <FormSection title={t('targetForm.sections.target')}>
          <div className="grid gap-4 sm:grid-cols-2">
            <FormTextField<TargetFormInput>
              name="name"
              label={t('targetForm.name')}
              required
              autoComplete="off"
              placeholder="pbs-01"
            />
            <FormSelectField<TargetFormInput, BackupTargetType>
              name="type"
              label={t('targetForm.type')}
              options={typeOptions}
              required
            />
            <FormTextField<TargetFormInput>
              name="provider"
              label={t('targetForm.provider')}
              placeholder={t('targetForm.providerPlaceholder')}
              autoComplete="off"
            />
            <FormTextField<TargetFormInput>
              name="endpoint"
              label={t('targetForm.endpoint')}
              description={t('targetForm.endpointHint')}
              placeholder="pbs01.example.net:8007"
              autoComplete="off"
              spellCheck={false}
              mono
            />
          </div>
        </FormSection>
        <FormSection title={t('targetForm.sections.capacity')}>
          <TargetCapacityFields selectedAsset={target?.asset ?? null} />
          <FormNumberField<TargetFormInput>
            name="warn_threshold_pct"
            label={t('targetForm.threshold')}
            description={t('targetForm.thresholdHint')}
            required
            min={1}
            max={100}
            suffix="%"
            className="sm:max-w-[calc(50%-0.5rem)]"
          />
        </FormSection>
        <FormSection title={t('targetForm.sections.placement')}>
          <div className="grid gap-4 sm:grid-cols-2">
            {source === 'manual' ? (
              <FormAssetPickerField<TargetFormInput>
                name="asset_id"
                label={t('targetForm.host')}
                description={t('targetForm.hostHint')}
                selected={target?.asset ?? null}
              />
            ) : null}
            <FormLocationPickerField<TargetFormInput>
              name="location_id"
              label={t('targetForm.location')}
              selected={target?.location ?? null}
            />
          </div>
          <FormTextareaField<TargetFormInput> name="notes" label={t('targetForm.notes')} rows={3} />
        </FormSection>
      </Form>
    </SheetContent>
  )
}
