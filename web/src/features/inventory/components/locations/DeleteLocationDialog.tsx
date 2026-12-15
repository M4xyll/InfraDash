import { useTranslation } from 'react-i18next'

import type { Location } from '@/api/types'
import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { notify } from '@/components/ui/toast'

import { useDeleteLocation } from '../../api'

/** Confirmation before deleting a location (its assets stay, without location). */
export function DeleteLocationDialog({
  location,
  open,
  onOpenChange,
}: {
  /** Kept after closing so the text does not change during the exit animation. */
  location: Location | null
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation('inventory')
  const remove = useDeleteLocation()
  return (
    <ConfirmDialog
      open={open && location !== null}
      onOpenChange={onOpenChange}
      title={t('locations.deleteTitle', { name: location?.name ?? '' })}
      description={
        location && location.asset_count > 0
          ? t('locations.deleteWithAssets', { count: location.asset_count })
          : t('locations.deleteEmpty')
      }
      confirmLabel={t('locations.delete')}
      loading={remove.isPending}
      onConfirm={async () => {
        if (!location) return
        await remove.mutateAsync(location.id)
        notify.success(t('locations.toast.deleted', { name: location.name }))
      }}
    />
  )
}
