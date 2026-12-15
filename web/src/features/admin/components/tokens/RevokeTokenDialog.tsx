import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { ApiToken } from '@/api/types'
import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { notify } from '@/components/ui/toast'

import { useRevokeToken } from '../../api'
import { GuardCallout } from '../shared/GuardCallout'

export interface RevokeTokenDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  token: ApiToken | null
}

/** Confirms a token revocation (immediate and final). */
export function RevokeTokenDialog({ open, onOpenChange, token }: RevokeTokenDialogProps) {
  const { t } = useTranslation('admin')
  const [error, setError] = useState<unknown>(null)
  const revoke = useRevokeToken()
  if (!token) return null
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={(next) => {
        if (!next) setError(null)
        onOpenChange(next)
      }}
      title={t('tokens.revoke.title', { name: token.name })}
      description={
        token.kind === 'kiosk'
          ? t('tokens.revoke.descriptionKiosk')
          : t('tokens.revoke.description')
      }
      confirmLabel={t('tokens.revoke.action')}
      onConfirm={async () => {
        setError(null)
        try {
          await revoke.mutateAsync(token)
          notify.success(t('tokens.toast.revoked', { name: token.name }))
        } catch (e) {
          setError(e)
          throw e
        }
      }}
    >
      <GuardCallout error={error} />
    </ConfirmDialog>
  )
}
