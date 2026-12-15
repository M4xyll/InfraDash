import { KeyRound, MonitorPlay } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { useController, useWatch } from 'react-hook-form'

import type { CreateTokenResponse, Permission } from '@/api/types'
import { fieldErrorMessage } from '@/components/forms/fieldError'
import { Form } from '@/components/forms/Form'
import { FormError } from '@/components/forms/FormError'
import { FormRadioGroupField } from '@/components/forms/FormRadioGroupField'
import { FormTextField } from '@/components/forms/FormTextField'
import { useZodForm } from '@/components/forms/useZodForm'
import { SkeletonText } from '@/components/ui/Skeleton'
import { PERMISSIONS } from '@/lib/permissions'

import { useCreateToken } from '../../api'
import type { GrantContext } from '../../hooks/useGrantContext'
import { applyGuardErrorToForm } from '../../lib/guardForm'
import { grantableKeys, normalizeSelection } from '../../lib/permissionMatrix'
import { ADMIN_LIMITS, tokenSchema, type TokenValues } from '../../lib/schemas'
import { expiresInDays } from '../../lib/tokens'
import { Callout } from '../shared/Callout'
import { PermissionMatrix } from '../shared/PermissionMatrix'
import { TokenExpiryField } from './TokenExpiryField'

export interface CreateTokenFormProps {
  id: string
  catalog: readonly Permission[] | undefined
  grant: GrantContext
  onCreated: (result: CreateTokenResponse) => void
}

/** Name, kind, permissions (within the caller's own) and expiry of a new token. */
export function CreateTokenForm({ id, catalog, grant, onCreated }: CreateTokenFormProps) {
  const { t } = useTranslation('admin')
  const create = useCreateToken()
  const form = useZodForm(tokenSchema, {
    defaultValues: { name: '', kind: 'api', permissions: [], expiry: '90', custom_days: null },
  })
  const kind = useWatch({ control: form.control, name: 'kind' })
  const permissions = useController({ control: form.control, name: 'permissions' })
  const grantable = useMemo(
    () => grantableKeys(catalog ?? [], grant.permissions),
    [catalog, grant.permissions],
  )
  const canKiosk = grant.canGrant([PERMISSIONS.overviewRead])
  const permissionsError = fieldErrorMessage(permissions.fieldState.error)

  return (
    <Form
      id={id}
      form={form}
      onSubmit={async (values) => {
        try {
          const result = await create.mutateAsync({
            name: values.name,
            kind: values.kind,
            permissions:
              values.kind === 'kiosk'
                ? [PERMISSIONS.overviewRead]
                : normalizeSelection(new Set(values.permissions), catalog ?? []),
            expires_in_days: expiresInDays(values.expiry, values.custom_days),
          })
          onCreated(result)
        } catch (error) {
          if (!applyGuardErrorToForm(error, form, t)) throw error
        }
      }}
    >
      <FormError />
      <FormTextField<TokenValues>
        name="name"
        label={t('tokens.form.name')}
        description={t('tokens.form.nameHint')}
        maxLength={ADMIN_LIMITS.tokenName}
        autoComplete="off"
        required
      />
      <FormRadioGroupField<TokenValues, 'api' | 'kiosk'>
        name="kind"
        label={t('tokens.form.kind')}
        variant="cards"
        orientation="horizontal"
        options={[
          {
            value: 'api',
            label: t('tokens.kind.api'),
            description: t('tokens.form.kindApi'),
            icon: <KeyRound />,
          },
          {
            value: 'kiosk',
            label: t('tokens.kind.kiosk'),
            description: canKiosk ? t('tokens.form.kindKiosk') : t('tokens.form.kioskNotAllowed'),
            icon: <MonitorPlay />,
            disabled: !canKiosk,
          },
        ]}
      />
      {kind === 'kiosk' ? (
        <Callout icon={<MonitorPlay />} title={t('tokens.form.kioskScopeTitle')}>
          {t('tokens.form.kioskScope')}
        </Callout>
      ) : (
        <div className="flex flex-col gap-2">
          <span id={`${id}-perms`} className="text-sm font-medium text-fg">
            {t('tokens.form.permissions')}
          </span>
          <p className="-mt-1 text-xs text-fg-subtle">{t('tokens.form.permissionsHint')}</p>
          <div role="group" aria-labelledby={`${id}-perms`}>
            {catalog ? (
              <PermissionMatrix
                catalog={catalog}
                value={permissions.field.value}
                onChange={permissions.field.onChange}
                grantable={grantable}
                canGrantAll={grant.canGrantAll}
                allowFullAccess={grant.canGrantAll}
              />
            ) : (
              <SkeletonText lines={5} />
            )}
          </div>
          {permissionsError ? (
            <p role="alert" className="text-xs font-medium text-down">
              {permissionsError}
            </p>
          ) : null}
        </div>
      )}
      <TokenExpiryField />
    </Form>
  )
}
