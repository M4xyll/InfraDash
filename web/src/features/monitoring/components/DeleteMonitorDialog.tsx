import { useTranslation } from 'react-i18next'

import type { Monitor } from '@/api/types'
import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { notify } from '@/components/ui/toast'

import { useDeleteMonitor } from '../api'

export interface DeleteMonitorDialogProps {
  /** Kept while closing so the title does not flicker. */
  monitor: Pick<Monitor, 'id' | 'name'> | null
  open: boolean
  onOpenChange: (open: boolean) => void
  /** Called after the deletion succeeded (e.g. leave the detail page). */
  onDeleted?: () => void
}

/** Confirms the deletion of a monitor and its whole result history. */
export function DeleteMonitorDialog({
  monitor,
  open,
  onOpenChange,
  onDeleted,
}: DeleteMonitorDialogProps) {
  const { t } = useTranslation('monitoring')
  const remove = useDeleteMonitor()
  return (
    <ConfirmDialog
      open={open && monitor !== null}
      onOpenChange={onOpenChange}
      title={t('delete.title', { name: monitor?.name ?? '' })}
      description={t('delete.description')}
      confirmLabel={t('delete.confirm')}
      onConfirm={async () => {
        if (!monitor) return
        await remove.mutateAsync(monitor.id)
        notify.success(t('toast.deleted', { name: monitor.name }))
        onDeleted?.()
      }}
    />
  )
}
