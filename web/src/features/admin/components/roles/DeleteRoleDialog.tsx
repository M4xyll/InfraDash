import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { Role } from '@/api/types'
import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { notify } from '@/components/ui/toast'

import { useDeleteRole } from '../../api'
import { GuardCallout } from '../shared/GuardCallout'

export interface DeleteRoleDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  role: Role | null
  /** Called after the role is gone (closes the editor). */
  onDeleted: () => void
}

/** Confirms a role deletion; "still assigned" and "system role" guards show inline. */
export function DeleteRoleDialog({ open, onOpenChange, role, onDeleted }: DeleteRoleDialogProps) {
  const { t } = useTranslation('admin')
  const [error, setError] = useState<unknown>(null)
  const remove = useDeleteRole()
  if (!role) return null
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={(next) => {
        if (!next) setError(null)
        onOpenChange(next)
      }}
      title={t('roles.delete.title', { name: role.name })}
      description={t('roles.delete.description')}
      confirmLabel={t('roles.delete.action')}
      onConfirm={async () => {
        setError(null)
        try {
          await remove.mutateAsync(role.id)
          notify.success(t('roles.toast.deleted', { name: role.name }))
          onDeleted()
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
