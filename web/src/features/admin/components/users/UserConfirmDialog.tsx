import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { User } from '@/api/types'
import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { notify } from '@/components/ui/toast'

import { useDeleteUser, useResetUserTwoFactor, useUpdateUser } from '../../api'
import { GuardCallout } from '../shared/GuardCallout'

export type UserConfirmAction = 'resetTwoFactor' | 'toggleActive' | 'delete'

export interface UserConfirmDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  action: UserConfirmAction
  user: User | null
}

/**
 * Confirmation of the consequential user actions (reset 2FA, deactivate,
 * delete). Server guards (last administrator, own account) are explained
 * inside the dialog, which stays open.
 */
export function UserConfirmDialog({ open, onOpenChange, action, user }: UserConfirmDialogProps) {
  const { t } = useTranslation('admin')
  const [error, setError] = useState<unknown>(null)
  const update = useUpdateUser()
  const reset2fa = useResetUserTwoFactor()
  const remove = useDeleteUser()
  if (!user) return null
  const name = user.display_name || user.username
  const activating = action === 'toggleActive' && !user.is_active
  const key = action === 'toggleActive' ? (activating ? 'activate' : 'deactivate') : action

  const run = async () => {
    setError(null)
    try {
      if (action === 'delete') await remove.mutateAsync(user.id)
      else if (action === 'resetTwoFactor') await reset2fa.mutateAsync(user.id)
      else await update.mutateAsync({ id: user.id, body: { is_active: activating } })
      notify.success(t(`users.confirm.${key}.toast`, { name }))
    } catch (e) {
      setError(e)
      throw e
    }
  }

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={(next) => {
        if (!next) setError(null)
        onOpenChange(next)
      }}
      tone={activating ? 'default' : 'danger'}
      title={t(`users.confirm.${key}.title`, { name })}
      description={t(`users.confirm.${key}.description`, { name })}
      confirmLabel={t(`users.confirm.${key}.action`)}
      confirmationText={action === 'delete' ? user.username : undefined}
      onConfirm={run}
    >
      <GuardCallout error={error} />
    </ConfirmDialog>
  )
}
