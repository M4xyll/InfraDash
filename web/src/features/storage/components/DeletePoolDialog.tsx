import { useTranslation } from 'react-i18next'

import type { StoragePool } from '@/api/types'
import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { notify } from '@/components/ui/toast'

import { useDeletePool } from '../api'
import { isDiscovered } from '../lib/poolTypes'

export interface DeletePoolDialogProps {
  pool: StoragePool | null
  open: boolean
  onOpenChange: (open: boolean) => void
  onDeleted?: () => void
}

/** Confirms deleting a pool (typed when it still holds allocations). */
export function DeletePoolDialog({ pool, open, onOpenChange, onDeleted }: DeletePoolDialogProps) {
  const { t } = useTranslation('storage')
  const remove = useDeletePool()
  const count = pool?.allocation_count ?? 0
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('deletePool.title', { name: pool?.name ?? '' })}
      description={
        count > 0 ? t('deletePool.description', { count }) : t('deletePool.descriptionEmpty')
      }
      confirmLabel={t('deletePool.confirm')}
      confirmationText={pool && count > 0 ? pool.name : undefined}
      onConfirm={async () => {
        if (!pool) return
        await remove.mutateAsync(pool.id)
        notify.success(t('deletePool.done', { name: pool.name }))
        onDeleted?.()
      }}
    >
      {pool && isDiscovered(pool) ? (
        <p className="rounded-md border border-line bg-surface-2 px-3 py-2 text-xs text-fg-muted">
          {t('deletePool.discovered', { source: t(`source.${pool.source}`) })}
        </p>
      ) : null}
    </ConfirmDialog>
  )
}
