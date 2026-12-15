import { useTranslation } from 'react-i18next'

import type { BackupTarget } from '@/api/types'
import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { notify } from '@/components/ui/toast'

import { useDeleteTarget } from '../api'

export interface DeleteTargetDialogProps {
  target: BackupTarget | null
  open: boolean
  onOpenChange: (open: boolean) => void
  onDeleted?: (target: BackupTarget) => void
}

/**
 * Confirms deleting a target. Its jobs are deleted with it (and their run
 * history), so a target that still has jobs needs its name typed.
 */
export function DeleteTargetDialog({
  target,
  open,
  onOpenChange,
  onDeleted,
}: DeleteTargetDialogProps) {
  const { t } = useTranslation('backups')
  const remove = useDeleteTarget()
  const jobs = target?.jobs_count ?? 0
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('deleteTarget.title', { name: target?.name ?? '' })}
      description={
        jobs > 0
          ? t('deleteTarget.description', { count: jobs })
          : t('deleteTarget.descriptionEmpty')
      }
      confirmLabel={t('deleteTarget.confirm')}
      confirmationText={target && jobs > 0 ? target.name : undefined}
      onConfirm={async () => {
        if (!target) return
        await remove.mutateAsync(target.id)
        notify.success(t('deleteTarget.done', { name: target.name }))
        onDeleted?.(target)
      }}
    />
  )
}
