import { UserPlus, UserRoundPen } from 'lucide-react'
import { useIsMutating } from '@tanstack/react-query'
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import type { Role, User } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { Sheet, SheetContent } from '@/components/ui/Sheet'

import { userMutationKeys } from '../../api'
import { focusFirstField } from '../../lib/focusFirstField'
import { CreateUserForm } from './CreateUserForm'
import { EditUserForm } from './EditUserForm'

export interface UserFormSheetProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** null = create a user. */
  user: User | null
  roles: readonly Role[] | undefined
  rolesLoading: boolean
  selfId: string | undefined
  canGrant: (perms: readonly string[]) => boolean
}

/** Side panel to create or edit an account. */
export function UserFormSheet({
  open,
  onOpenChange,
  user,
  roles,
  rolesLoading,
  selfId,
  canGrant,
}: UserFormSheetProps) {
  const { t } = useTranslation('admin')
  const formId = useId()
  const close = () => onOpenChange(false)
  const editing = user !== null
  const saving =
    useIsMutating({ mutationKey: editing ? userMutationKeys.update : userMutationKeys.create }) > 0
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        size="md"
        onOpenAutoFocus={focusFirstField(formId)}
        icon={editing ? <UserRoundPen /> : <UserPlus />}
        title={editing ? t('users.form.editTitle') : t('users.form.createTitle')}
        description={
          editing ? user.display_name || user.username : t('users.form.createDescription')
        }
        footer={
          <>
            <Button variant="ghost" onClick={close}>
              {t('common:actions.cancel')}
            </Button>
            <Button type="submit" form={formId} variant="primary" loading={saving}>
              {editing ? t('common:actions.save') : t('users.form.create')}
            </Button>
          </>
        }
      >
        {editing ? (
          <EditUserForm
            id={formId}
            user={user}
            roles={roles}
            rolesLoading={rolesLoading}
            isSelf={user.id === selfId}
            canGrant={canGrant}
            onDone={close}
          />
        ) : (
          <CreateUserForm
            id={formId}
            roles={roles}
            rolesLoading={rolesLoading}
            canGrant={canGrant}
            onDone={close}
          />
        )}
      </SheetContent>
    </Sheet>
  )
}
