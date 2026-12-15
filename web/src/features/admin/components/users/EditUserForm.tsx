import { useTranslation } from 'react-i18next'

import type { Role, UpdateUserRequest, User } from '@/api/types'
import { KeyValueGrid } from '@/components/data/KeyValueGrid'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Form } from '@/components/forms/Form'
import { FormError } from '@/components/forms/FormError'
import { useZodForm } from '@/components/forms/useZodForm'
import { notify } from '@/components/ui/toast'
import { formatDateTime } from '@/lib/format'

import { useUpdateUser } from '../../api'
import { applyGuardErrorToForm } from '../../lib/guardForm'
import { editUserSchema } from '../../lib/schemas'
import { Callout } from '../shared/Callout'
import { UserIdentityFields } from './UserIdentityFields'

export interface EditUserFormProps {
  id: string
  user: User
  roles: readonly Role[] | undefined
  rolesLoading: boolean
  isSelf: boolean
  canGrant: (perms: readonly string[]) => boolean
  onDone: () => void
}

/** Body of the edit-user sheet: PATCH /users/{id} with the changed fields only. */
export function EditUserForm({
  id,
  user,
  roles,
  rolesLoading,
  isSelf,
  canGrant,
  onDone,
}: EditUserFormProps) {
  const { t } = useTranslation('admin')
  const update = useUpdateUser()
  const form = useZodForm(editUserSchema, {
    defaultValues: {
      display_name: user.display_name,
      username: user.username,
      email: user.email,
      role_id: user.role.id,
    },
  })

  return (
    <Form
      id={id}
      form={form}
      onSubmit={async (values) => {
        const dirty = form.formState.dirtyFields
        const body: UpdateUserRequest = {}
        if (dirty.display_name) body.display_name = values.display_name
        if (dirty.username) body.username = values.username
        if (dirty.email) body.email = values.email
        if (dirty.role_id) body.role_id = values.role_id
        if (Object.keys(body).length === 0) return onDone()
        try {
          await update.mutateAsync({ id: user.id, body })
          notify.success(t('users.toast.updated', { name: values.display_name || values.username }))
          onDone()
        } catch (error) {
          if (!applyGuardErrorToForm(error, form, t)) throw error
        }
      }}
    >
      {isSelf ? (
        <Callout title={t('users.form.selfTitle')}>{t('users.form.selfHint')}</Callout>
      ) : null}
      <FormError />
      <UserIdentityFields
        roles={roles}
        rolesLoading={rolesLoading}
        canGrant={canGrant}
        keepRoleId={user.role.id}
      />
      <div className="mt-2 rounded-lg border border-line-subtle bg-surface-2/40 p-3.5">
        <KeyValueGrid
          items={[
            {
              label: t('users.columns.lastLogin'),
              value: <TimeAgo date={user.last_login_at} fallback={t('users.neverSignedIn')} />,
            },
            { label: t('users.form.createdAt'), value: formatDateTime(user.created_at) },
            {
              label: t('users.columns.twoFactor'),
              value: user.totp_enabled ? t('users.twoFactor.on') : t('users.twoFactor.off'),
            },
            {
              label: t('users.form.passwordState'),
              value: user.must_change_password
                ? t('users.form.passwordMustChange')
                : t('users.form.passwordSet'),
            },
          ]}
        />
      </div>
    </Form>
  )
}
