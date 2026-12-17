import { useEffect, useId } from 'react'
import { useTranslation } from 'react-i18next'

import type { Settings } from '@/api/types'
import { Form } from '@/components/forms/Form'
import { FormError } from '@/components/forms/FormError'
import { useZodForm } from '@/components/forms/useZodForm'
import { notify } from '@/components/ui/toast'

import { useUpdateSettings } from '../api'
import { countDirty } from '../lib/dirty'
import { fromFormValues, settingsPatch, settingsSchema, toFormValues } from '../lib/schema'
import { applySettingsErrorToForm } from '../lib/serverErrors'
import { AlertsSection } from './AlertsSection'
import { BandwidthSection } from './BandwidthSection'
import { GeneralSection } from './GeneralSection'
import { LeaveGuard } from './LeaveGuard'
import { ModulesSection } from './ModulesSection'
import { RealtimeSection } from './RealtimeSection'
import { RetentionSection } from './RetentionSection'
import { SecuritySection } from './SecuritySection'
import { UnsavedChangesBar } from './UnsavedChangesBar'

export interface SettingsFormProps {
  settings: Settings
  readOnly: boolean
}

/** Every instance setting in one form; only the changed keys are sent. */
export function SettingsForm({ settings, readOnly }: SettingsFormProps) {
  const { t } = useTranslation('settings')
  const formId = useId()
  const update = useUpdateSettings()
  const form = useZodForm(settingsSchema, { defaultValues: toFormValues(settings) })
  const { isDirty, dirtyFields, isSubmitting } = form.formState
  const dirtyCount = readOnly ? 0 : countDirty(dirtyFields)

  // Follow server changes (another administrator, refetch) unless the user is editing.
  useEffect(() => {
    if (!form.formState.isDirty) form.reset(toFormValues(settings))
  }, [settings, form])

  return (
    <Form
      id={formId}
      form={form}
      onSubmit={async (values) => {
        const patch = settingsPatch(settings, fromFormValues(values))
        if (Object.keys(patch).length === 0) {
          form.reset(toFormValues(settings))
          return
        }
        let saved: Settings
        try {
          saved = await update.mutateAsync(patch)
        } catch (error) {
          if (applySettingsErrorToForm(error, form)) return
          throw error
        }
        form.reset(toFormValues(saved))
        notify.success(
          t('toast.saved'),
          t('toast.savedDetail', { count: Object.keys(patch).length }),
        )
      }}
      className="gap-0"
    >
      <FormError className="mb-4" />
      <fieldset disabled={readOnly} className="min-w-0">
        <legend className="sr-only">{t('title')}</legend>
        <GeneralSection readOnly={readOnly} />
        <ModulesSection readOnly={readOnly} />
        <BandwidthSection />
        <RealtimeSection />
        <RetentionSection />
        <SecuritySection readOnly={readOnly} />
        <AlertsSection />
      </fieldset>
      <UnsavedChangesBar
        count={dirtyCount}
        formId={formId}
        saving={isSubmitting}
        onDiscard={() => form.reset(toFormValues(settings))}
      />
      <LeaveGuard when={!readOnly && isDirty && !isSubmitting} />
    </Form>
  )
}
