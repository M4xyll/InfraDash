import { Activity, Pencil } from 'lucide-react'
import { useId } from 'react'
import { useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import type { Monitor } from '@/api/types'
import { Form } from '@/components/forms/Form'
import { FormAssetPickerField } from '@/components/forms/FormAssetPickerField'
import { FormError } from '@/components/forms/FormError'
import { FormSwitchField } from '@/components/forms/FormSwitchField'
import { useZodForm } from '@/components/forms/useZodForm'
import { Button } from '@/components/ui/Button'
import { Sheet, SheetContent } from '@/components/ui/Sheet'
import { notify } from '@/components/ui/toast'

import { useCreateMonitor, useUpdateMonitor } from '../../api'
import {
  monitorFormDefaults,
  monitorFormSchema,
  toMonitorPatch,
  toMonitorRequest,
  type MonitorFormOutput,
  type MonitorFormValues,
} from '../../lib/monitorSchema'
import { FormSection } from './FormSection'
import { HttpFields } from './HttpFields'
import { TargetFields } from './TargetFields'
import { TimingFields } from './TimingFields'

export interface MonitorFormSheetProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** Monitor to edit; omit to create. */
  monitor?: Monitor | null
  /** Pre-selected asset when creating from an asset context. */
  defaultAssetId?: string | null
  /** Called with the saved monitor. */
  onSaved?: (monitor: Monitor) => void
}

/** Create / edit sheet. The form is remounted on each opening, so it never shows stale values. */
export function MonitorFormSheet({
  open,
  onOpenChange,
  monitor,
  defaultAssetId,
  onSaved,
}: MonitorFormSheetProps) {
  const { t } = useTranslation('monitoring')
  const formId = useId()
  const create = useCreateMonitor()
  const update = useUpdateMonitor()
  const editing = Boolean(monitor)
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        size="lg"
        icon={editing ? <Pencil /> : <Activity />}
        title={editing ? t('form.editTitle', { name: monitor?.name ?? '' }) : t('form.createTitle')}
        description={editing ? t('form.editDescription') : t('form.createDescription')}
        footer={
          <>
            <Button variant="ghost" onClick={() => onOpenChange(false)}>
              {t('common:actions.cancel')}
            </Button>
            <Button
              type="submit"
              form={formId}
              variant="primary"
              loading={create.isPending || update.isPending}
            >
              {editing ? t('common:actions.save') : t('form.submitCreate')}
            </Button>
          </>
        }
      >
        <MonitorForm
          id={formId}
          monitor={monitor ?? null}
          defaultAssetId={defaultAssetId ?? null}
          onSubmit={async (values) => {
            const saved = monitor
              ? await update.mutateAsync({ id: monitor.id, body: toMonitorPatch(values) })
              : await create.mutateAsync(toMonitorRequest(values))
            notify.success(t(monitor ? 'toast.updated' : 'toast.created', { name: saved.name }))
            onSaved?.(saved)
            onOpenChange(false)
          }}
        />
      </SheetContent>
    </Sheet>
  )
}

function MonitorForm({
  id,
  monitor,
  defaultAssetId,
  onSubmit,
}: {
  id: string
  monitor: Monitor | null
  defaultAssetId: string | null
  onSubmit: (values: MonitorFormOutput) => Promise<void>
}) {
  const { t } = useTranslation('monitoring')
  const form = useZodForm(monitorFormSchema, {
    defaultValues: monitorFormDefaults(monitor, defaultAssetId),
  })
  const type = useWatch({ control: form.control, name: 'type' })
  return (
    <Form form={form} onSubmit={onSubmit} id={id} className="gap-7">
      <TargetFields />
      {type === 'http' ? <HttpFields /> : null}
      <TimingFields />
      <FormSection title={t('form.sections.options')}>
        <FormAssetPickerField<MonitorFormValues>
          name="asset_id"
          label={t('form.asset')}
          description={t('form.assetHelp')}
          selected={monitor?.asset ?? null}
          placeholder={t('form.assetPlaceholder')}
          clearable
        />
        <FormSwitchField<MonitorFormValues>
          name="enabled"
          label={t('form.enabled')}
          description={t('form.enabledHelp')}
        />
      </FormSection>
      <FormError />
    </Form>
  )
}
