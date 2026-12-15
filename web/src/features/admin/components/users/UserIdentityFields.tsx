import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { Role } from '@/api/types'
import { FormSelectField } from '@/components/forms/FormSelectField'
import { FormTextField } from '@/components/forms/FormTextField'
import type { SelectOption } from '@/components/ui/Select'

import { ADMIN_LIMITS, type EditUserValues } from '../../lib/schemas'

export interface UserIdentityFieldsProps {
  roles: readonly Role[] | undefined
  rolesLoading: boolean
  canGrant: (perms: readonly string[]) => boolean
  /** Role ids that stay selectable even beyond the caller's rights (the current one). */
  keepRoleId?: string
}

/** Display name, username, email and role: shared by the create and edit forms. */
export function UserIdentityFields({
  roles,
  rolesLoading,
  canGrant,
  keepRoleId,
}: UserIdentityFieldsProps) {
  const { t } = useTranslation('admin')
  const roleOptions = useMemo<SelectOption[]>(
    () =>
      (roles ?? []).map((role) => {
        const allowed = canGrant(role.permissions)
        return {
          value: role.id,
          label: role.name,
          textValue: role.name,
          disabled: !allowed && role.id !== keepRoleId,
          description: allowed ? role.description || undefined : t('users.form.roleExceeds'),
        }
      }),
    [roles, canGrant, keepRoleId, t],
  )
  return (
    <>
      <FormTextField<EditUserValues>
        name="display_name"
        label={t('users.form.displayName')}
        description={t('users.form.displayNameHint')}
        autoComplete="off"
        maxLength={ADMIN_LIMITS.displayName}
      />
      <div className="grid gap-4 sm:grid-cols-2">
        <FormTextField<EditUserValues>
          name="username"
          label={t('users.form.username')}
          autoComplete="off"
          spellCheck={false}
          required
          mono
        />
        <FormTextField<EditUserValues>
          name="email"
          type="email"
          label={t('users.form.email')}
          autoComplete="off"
          spellCheck={false}
          required
        />
      </div>
      <FormSelectField<EditUserValues>
        name="role_id"
        label={t('users.form.role')}
        description={t('users.form.roleHint')}
        options={roleOptions}
        placeholder={rolesLoading ? t('users.form.rolesLoading') : t('users.form.rolePlaceholder')}
        disabled={rolesLoading}
        required
      />
    </>
  )
}
