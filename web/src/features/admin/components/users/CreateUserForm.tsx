import { useEffect, useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { useWatch } from 'react-hook-form'

import type { Role } from '@/api/types'
import { Form } from '@/components/forms/Form'
import { FormCheckboxField } from '@/components/forms/FormCheckboxField'
import { FormError } from '@/components/forms/FormError'
import { useZodForm } from '@/components/forms/useZodForm'
import { notify } from '@/components/ui/toast'

import { useCreateUser } from '../../api'
import { applyGuardErrorToForm } from '../../lib/guardForm'
import { createUserSchema, type CreateUserValues } from '../../lib/schemas'
import { GeneratedPasswordField } from './GeneratedPasswordField'
import { UserIdentityFields } from './UserIdentityFields'

export interface CreateUserFormProps {
  id: string
  roles: readonly Role[] | undefined
  rolesLoading: boolean
  canGrant: (perms: readonly string[]) => boolean
  onDone: () => void
}

/** Body of the create-user sheet (POST /users). */
export function CreateUserForm({ id, roles, rolesLoading, canGrant, onDone }: CreateUserFormProps) {
  const { t } = useTranslation('admin')
  const create = useCreateUser()
  // Least-privileged grantable role as a safe default, built-in roles (viewer) before
  // narrow custom ones that only make sense for a specific team.
  const defaultRole = useMemo(() => {
    const grantable = (roles ?? []).filter((r) => canGrant(r.permissions))
    grantable.sort(
      (a, b) =>
        Number(b.is_system) - Number(a.is_system) || a.permissions.length - b.permissions.length,
    )
    return grantable.find((r) => !r.permissions.includes('*'))?.id ?? grantable[0]?.id ?? ''
  }, [roles, canGrant])
  const form = useZodForm(createUserSchema, {
    defaultValues: {
      display_name: '',
      username: '',
      email: '',
      role_id: defaultRole,
      password: '',
      must_change_password: true,
    },
  })
  const [username, email] = useWatch({ control: form.control, name: ['username', 'email'] })
  const identity = useMemo(() => [username, email], [username, email])

  // Roles may arrive after the sheet opened.
  useEffect(() => {
    if (!form.getValues('role_id') && defaultRole) form.setValue('role_id', defaultRole)
  }, [form, defaultRole])

  return (
    <Form
      id={id}
      form={form}
      onSubmit={async (values) => {
        try {
          const user = await create.mutateAsync({
            email: values.email,
            username: values.username,
            display_name: values.display_name,
            password: values.password,
            role_id: values.role_id,
            must_change_password: values.must_change_password,
          })
          notify.success(t('users.toast.created', { name: user.display_name || user.username }))
          onDone()
        } catch (error) {
          if (!applyGuardErrorToForm(error, form, t)) throw error
        }
      }}
    >
      <FormError />
      <UserIdentityFields roles={roles} rolesLoading={rolesLoading} canGrant={canGrant} />
      <GeneratedPasswordField<CreateUserValues>
        name="password"
        label={t('users.form.password')}
        identity={identity}
      />
      <FormCheckboxField<CreateUserValues>
        name="must_change_password"
        label={t('users.form.mustChange')}
        description={t('users.form.mustChangeHint')}
      />
    </Form>
  )
}
