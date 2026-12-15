import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { useController } from 'react-hook-form'

import type { Permission, Role, UpdateRoleRequest } from '@/api/types'
import { fieldErrorMessage } from '@/components/forms/fieldError'
import { Form } from '@/components/forms/Form'
import { FormError } from '@/components/forms/FormError'
import { FormTextareaField } from '@/components/forms/FormTextareaField'
import { FormTextField } from '@/components/forms/FormTextField'
import { useZodForm } from '@/components/forms/useZodForm'
import { notify } from '@/components/ui/toast'

import { useCreateRole, useUpdateRole } from '../../api'
import type { GrantContext } from '../../hooks/useGrantContext'
import { applyGuardErrorToForm } from '../../lib/guardForm'
import { grantableKeys, normalizeSelection } from '../../lib/permissionMatrix'
import { ADMIN_LIMITS, roleSchema } from '../../lib/schemas'
import { PermissionMatrix } from '../shared/PermissionMatrix'

export interface RoleFormProps {
  id: string
  /** Role being edited; null to create (optionally prefilled from `template`). */
  role: Role | null
  template: Role | null
  catalog: readonly Permission[]
  grant: GrantContext
  readOnly: boolean
  onDone: () => void
}

/** Name, description and permission matrix of a role. */
export function RoleForm({ id, role, template, catalog, grant, readOnly, onDone }: RoleFormProps) {
  const { t } = useTranslation('admin')
  const create = useCreateRole()
  const update = useUpdateRole()
  const source = role ?? template
  const form = useZodForm(roleSchema, {
    defaultValues: {
      name: role ? role.name : template ? t('roles.copyName', { name: template.name }) : '',
      description: source?.description ?? '',
      // Duplicates only keep what the caller may grant.
      permissions: source
        ? role
          ? [...source.permissions]
          : source.permissions.filter((p) => grant.canGrant([p]))
        : [],
    },
  })
  const permissions = useController({ control: form.control, name: 'permissions' })
  const grantable = useMemo(
    () => grantableKeys(catalog, grant.permissions),
    [catalog, grant.permissions],
  )
  const permissionsError = fieldErrorMessage(permissions.fieldState.error)

  return (
    <Form
      id={id}
      form={form}
      onSubmit={async (values) => {
        const perms = normalizeSelection(new Set(values.permissions), catalog)
        try {
          if (role) {
            const dirty = form.formState.dirtyFields
            const body: UpdateRoleRequest = {}
            if (dirty.name) body.name = values.name
            if (dirty.description) body.description = values.description
            if (dirty.permissions) body.permissions = perms
            if (Object.keys(body).length > 0) await update.mutateAsync({ id: role.id, body })
            notify.success(t('roles.toast.updated', { name: values.name }))
          } else {
            await create.mutateAsync({
              name: values.name,
              description: values.description,
              permissions: perms,
            })
            notify.success(t('roles.toast.created', { name: values.name }))
          }
          onDone()
        } catch (error) {
          if (!applyGuardErrorToForm(error, form, t)) throw error
        }
      }}
    >
      <FormError />
      <fieldset disabled={readOnly} className="flex min-w-0 flex-col gap-4">
        <FormTextField
          name="name"
          label={t('roles.form.name')}
          required
          maxLength={ADMIN_LIMITS.roleName}
          readOnly={readOnly}
          autoComplete="off"
        />
        <FormTextareaField
          name="description"
          label={t('roles.form.description')}
          description={t('roles.form.descriptionHint')}
          maxLength={ADMIN_LIMITS.roleDescription}
          rows={2}
          readOnly={readOnly}
        />
      </fieldset>
      <div className="flex flex-col gap-2">
        <span id={`${id}-perms`} className="text-sm font-medium text-fg">
          {t('roles.form.permissions')}
        </span>
        <p className="-mt-1 text-xs text-fg-subtle">{t('roles.form.permissionsHint')}</p>
        <div role="group" aria-labelledby={`${id}-perms`}>
          <PermissionMatrix
            catalog={catalog}
            value={permissions.field.value}
            onChange={readOnly ? undefined : permissions.field.onChange}
            grantable={grantable}
            canGrantAll={grant.canGrantAll}
          />
        </div>
        {permissionsError ? (
          <p role="alert" className="text-xs font-medium text-down">
            {permissionsError}
          </p>
        ) : null}
      </div>
    </Form>
  )
}
