import { useTranslation } from 'react-i18next'

import type { IPAddress } from '@/api/types'
import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { notify } from '@/components/ui/toast'

import { useReleaseAddress } from '../api'

export interface ReleaseAddressDialogProps {
  ip: IPAddress | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

/** Confirms releasing (deleting) an address record. */
export function ReleaseAddressDialog({ ip, open, onOpenChange }: ReleaseAddressDialogProps) {
  const { t } = useTranslation('ipam')
  const release = useReleaseAddress()
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('release.title', { address: ip?.address ?? '' })}
      description={
        ip?.asset
          ? t('release.descriptionAsset', { asset: ip.asset.name })
          : t('release.description')
      }
      confirmLabel={t('release.confirm')}
      onConfirm={async () => {
        if (!ip) return
        await release.mutateAsync(ip)
        notify.success(t('release.done', { address: ip.address }))
      }}
    />
  )
}
