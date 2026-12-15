import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { notify } from '@/components/ui/toast'

import { useRevokeSession, useRevokeSessions } from '../../api'

/** What to sign out: one device, or every session except this one. */
export type RevokeTarget =
  { kind: 'one'; id: string; label: string } | { kind: 'others'; ids: string[] }

export interface RevokeSessionDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  target: RevokeTarget | null
}

/** Confirms signing out a device (or all the others); effective immediately. */
export function RevokeSessionDialog({ open, onOpenChange, target }: RevokeSessionDialogProps) {
  const { t } = useTranslation('profile')
  const revokeOne = useRevokeSession()
  const revokeMany = useRevokeSessions()
  if (!target) return null
  const one = target.kind === 'one'
  const count = one ? 1 : target.ids.length

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title={
        one
          ? t('sessions.revoke.title', { device: target.label })
          : t('sessions.revokeOthers.title')
      }
      description={
        one ? t('sessions.revoke.description') : t('sessions.revokeOthers.description', { count })
      }
      confirmLabel={one ? t('sessions.revoke.action') : t('sessions.revokeOthers.action')}
      onConfirm={async () => {
        try {
          if (one) await revokeOne.mutateAsync(target.id)
          else await revokeMany.mutateAsync(target.ids)
          notify.success(
            one
              ? t('sessions.revoke.toast', { device: target.label })
              : t('sessions.revokeOthers.toast', { count }),
          )
        } catch (error) {
          notify.error(error, t('sessions.revoke.error'))
          throw error
        }
      }}
    />
  )
}
