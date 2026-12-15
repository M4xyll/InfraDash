import { CalendarClock } from 'lucide-react'
import { createElement, useId, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { BackupJob, BackupTarget } from '@/api/types'
import {
  Form,
  FormAssetPickerField,
  FormError,
  FormSelectField,
  FormSwitchField,
  FormTextareaField,
  FormTextField,
  useZodForm,
} from '@/components/forms'
import { Button } from '@/components/ui/Button'
import { Sheet, SheetContent } from '@/components/ui/Sheet'
import { notify } from '@/components/ui/toast'

import { useCreateJob, useUpdateJob } from '../api'
import { useOpenSession } from '../hooks/useOpenSession'
import {
  jobDefaults,
  jobSchema,
  toJobRequest,
  type JobFormInput,
  type JobFormValues,
} from '../lib/backupSchemas'
import { TARGET_TYPE_ICONS } from '../lib/targetTypes'
import { sortTargets } from '../lib/targetSummary'
import { FormSection } from './FormSection'

/** What the sheet edits: a job, or a new job (optionally preset on a target). */
export type JobFormTarget = { mode: 'edit'; job: BackupJob } | { mode: 'create'; targetId?: string }

export interface JobFormSheetProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  subject: JobFormTarget
  targets: readonly BackupTarget[]
}

/** Create or edit a backup job. */
export function JobFormSheet({ open, onOpenChange, subject, targets }: JobFormSheetProps) {
  const session = useOpenSession(open)
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <JobFormContent
        key={session}
        subject={subject}
        targets={targets}
        onDone={() => onOpenChange(false)}
      />
    </Sheet>
  )
}

function JobFormContent({
  subject,
  targets,
  onDone,
}: {
  subject: JobFormTarget
  targets: readonly BackupTarget[]
  onDone: () => void
}) {
  const { t } = useTranslation('backups')
  const formId = useId()
  const create = useCreateJob()
  const update = useUpdateJob()
  const job = subject.mode === 'edit' ? subject.job : null
  const presetTarget = subject.mode === 'create' ? subject.targetId : undefined
  // A single target is the obvious choice: preselect it.
  const onlyTarget = targets.length === 1 ? targets[0]?.id : undefined
  const form = useZodForm(jobSchema, {
    defaultValues: jobDefaults(job, presetTarget ?? onlyTarget),
  })
  const pending = create.isPending || update.isPending

  const targetOptions = useMemo(
    () =>
      sortTargets(targets).map((target) => ({
        value: target.id,
        label: target.name,
        textValue: target.name,
        description: t(`types.${target.type}`),
        icon: createElement(TARGET_TYPE_ICONS[target.type], { 'aria-hidden': true }),
      })),
    [targets, t],
  )

  const submit = async (values: JobFormValues) => {
    const body = toJobRequest(values)
    const saved = job
      ? await update.mutateAsync({ id: job.id, body })
      : await create.mutateAsync(body)
    notify.success(t(job ? 'jobForm.updated' : 'jobForm.created', { name: saved.name }))
    onDone()
  }

  return (
    <SheetContent
      size="md"
      icon={<CalendarClock />}
      title={job ? t('jobForm.editTitle', { name: job.name }) : t('jobForm.createTitle')}
      description={job ? undefined : t('jobForm.createDescription')}
      footer={
        <>
          <Button variant="ghost" onClick={onDone} disabled={pending}>
            {t('common:actions.cancel')}
          </Button>
          <Button type="submit" form={formId} variant="primary" loading={pending}>
            {job ? t('jobForm.submitEdit') : t('jobForm.submitCreate')}
          </Button>
        </>
      }
    >
      <Form id={formId} form={form} onSubmit={submit} className="gap-6">
        <FormError />
        <FormSection title={t('jobForm.sections.job')}>
          <FormTextField<JobFormInput>
            name="name"
            label={t('jobForm.name')}
            required
            autoComplete="off"
            placeholder={t('jobForm.namePlaceholder')}
          />
          <FormSelectField<JobFormInput>
            name="target_id"
            label={t('jobForm.target')}
            options={targetOptions}
            placeholder={t('jobForm.targetPlaceholder')}
            required
          />
          <FormAssetPickerField<JobFormInput>
            name="asset_id"
            label={t('jobForm.asset')}
            description={t('jobForm.assetHint')}
            selected={job?.asset ?? null}
          />
        </FormSection>
        <FormSection title={t('jobForm.sections.policy')}>
          <FormTextField<JobFormInput>
            name="schedule"
            label={t('jobForm.schedule')}
            description={t('jobForm.scheduleHint')}
            placeholder="0 2 * * *"
            autoComplete="off"
            spellCheck={false}
            mono
          />
          <FormTextField<JobFormInput>
            name="retention"
            label={t('jobForm.retention')}
            description={t('jobForm.retentionHint')}
            placeholder={t('jobForm.retentionPlaceholder')}
            autoComplete="off"
            spellCheck={false}
          />
          <FormSwitchField<JobFormInput>
            name="enabled"
            label={t('jobForm.enabled')}
            description={t('jobForm.enabledHint')}
          />
        </FormSection>
        <FormSection title={t('jobForm.sections.notes')}>
          <FormTextareaField<JobFormInput> name="notes" label={t('jobForm.notes')} rows={3} />
        </FormSection>
      </Form>
    </SheetContent>
  )
}
