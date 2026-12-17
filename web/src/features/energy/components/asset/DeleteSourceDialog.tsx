import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { notify } from '@/components/ui/toast'

import { useDeleteSource } from '../../api'

/** Confirms removing a server's power source: polling stops, measured energy stays in the reports. */
export function DeleteSourceDialog({
  assetId,
  assetName,
  open,
  onOpenChange,
}: {
  assetId: string
  assetName: string
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation('energy')
  const remove = useDeleteSource(assetId)
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('sourceDelete.title', { name: assetName })}
      description={t('sourceDelete.description')}
      confirmLabel={t('sourceDelete.confirm')}
      onConfirm={async () => {
        await remove.mutateAsync()
        notify.success(t('sourceDelete.done', { name: assetName }))
      }}
    />
  )
}
