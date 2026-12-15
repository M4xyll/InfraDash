import { useTranslation } from 'react-i18next'

import type { BackupJob } from '@/api/types'
import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { notify } from '@/components/ui/toast'

import { useDeleteJob } from '../api'

export interface DeleteJobDialogProps {
  job: BackupJob | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

/** Confirms deleting a job (its scripts' reports start failing with 404). */
export function DeleteJobDialog({ job, open, onOpenChange }: DeleteJobDialogProps) {
  const { t } = useTranslation('backups')
  const remove = useDeleteJob()
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('deleteJob.title', { name: job?.name ?? '' })}
      description={t('deleteJob.description')}
      confirmLabel={t('deleteJob.confirm')}
      onConfirm={async () => {
        if (!job) return
        await remove.mutateAsync(job.id)
        notify.success(t('deleteJob.done', { name: job.name }))
      }}
    />
  )
}
