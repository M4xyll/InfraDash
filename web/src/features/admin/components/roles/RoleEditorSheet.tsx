import { useIsMutating } from '@tanstack/react-query'
import { Copy, Lock, ShieldCheck, ShieldPlus, Trash2 } from 'lucide-react'
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import type { Permission, Role } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { ErrorState } from '@/components/ui/ErrorState'
import { Sheet, SheetContent } from '@/components/ui/Sheet'
import { SkeletonText } from '@/components/ui/Skeleton'
import { Tooltip } from '@/components/ui/Tooltip'

import { roleSaveMutationKey } from '../../api'
import type { GrantContext } from '../../hooks/useGrantContext'
import { focusFirstField } from '../../lib/focusFirstField'
import { Callout } from '../shared/Callout'
import { RoleForm } from './RoleForm'

/** What the editor shows: a new role (maybe duplicated from another) or an existing one. */
export type RoleEditorTarget =
  { mode: 'create'; template: Role | null } | { mode: 'edit'; role: Role }

export interface RoleEditorSheetProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  target: RoleEditorTarget | null
  catalog: readonly Permission[] | undefined
  catalogError: unknown
  onRetryCatalog: () => void
  grant: GrantContext
  canWrite: boolean
  onDuplicate: (role: Role) => void
  onDelete: (role: Role) => void
}

/** Side panel to create, edit or inspect a role. */
export function RoleEditorSheet({
  open,
  onOpenChange,
  target,
  catalog,
  catalogError,
  onRetryCatalog,
  grant,
  canWrite,
  onDuplicate,
  onDelete,
}: RoleEditorSheetProps) {
  const { t } = useTranslation('admin')
  const formId = useId()
  const saving = useIsMutating({ mutationKey: roleSaveMutationKey }) > 0
  if (!target) return null
  const role = target.mode === 'edit' ? target.role : null
  const reason: 'system' | 'exceeds' | 'noWrite' | null = role?.is_system
    ? 'system'
    : !canWrite
      ? 'noWrite'
      : role && !grant.canGrant(role.permissions)
        ? 'exceeds'
        : null
  const readOnly = reason !== null
  const close = () => onOpenChange(false)

  const title = role
    ? readOnly
      ? role.name
      : t('roles.editor.editTitle', { name: role.name })
    : t('roles.editor.createTitle')

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        size="lg"
        onOpenAutoFocus={readOnly ? undefined : focusFirstField(formId)}
        icon={role?.is_system ? <Lock /> : role ? <ShieldCheck /> : <ShieldPlus />}
        title={title}
        description={
          role
            ? t('roles.userCount', { count: role.user_count })
            : t('roles.editor.createDescription')
        }
        footer={
          readOnly ? (
            <>
              {role && canWrite ? (
                <Button icon={<Copy />} onClick={() => onDuplicate(role)} className="sm:mr-auto">
                  {t('roles.editor.duplicate')}
                </Button>
              ) : null}
              <Button variant="ghost" onClick={close}>
                {t('common:actions.close')}
              </Button>
            </>
          ) : (
            <>
              {role ? (
                <Tooltip
                  content={
                    role.user_count > 0 ? t('roles.delete.inUse', { count: role.user_count }) : null
                  }
                >
                  <span className="mr-auto inline-flex">
                    <Button
                      variant="ghost"
                      icon={<Trash2 />}
                      className="text-down hover:not-disabled:text-down"
                      disabled={role.user_count > 0}
                      onClick={() => onDelete(role)}
                    >
                      {t('roles.delete.action')}
                    </Button>
                  </span>
                </Tooltip>
              ) : null}
              <Button variant="ghost" onClick={close}>
                {t('common:actions.cancel')}
              </Button>
              <Button type="submit" form={formId} variant="primary" loading={saving}>
                {role ? t('common:actions.save') : t('roles.editor.create')}
              </Button>
            </>
          )
        }
      >
        <div className="flex flex-col gap-4">
          {reason ? (
            <Callout icon={<Lock />} title={t(`roles.readOnly.${reason}.title`)}>
              {t(`roles.readOnly.${reason}.description`)}
            </Callout>
          ) : null}
          {catalog ? (
            <RoleForm
              // A new target (duplicate from the editor) needs fresh form defaults.
              key={
                role
                  ? role.id
                  : `new-${target.mode === 'create' ? (target.template?.id ?? '') : ''}`
              }
              id={formId}
              role={role}
              template={target.mode === 'create' ? target.template : null}
              catalog={catalog}
              grant={grant}
              readOnly={readOnly}
              onDone={close}
            />
          ) : catalogError ? (
            <ErrorState error={catalogError} onRetry={onRetryCatalog} size="compact" />
          ) : (
            <SkeletonText lines={6} />
          )}
        </div>
      </SheetContent>
    </Sheet>
  )
}
