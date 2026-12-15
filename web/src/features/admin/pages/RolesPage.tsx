import { ShieldPlus } from 'lucide-react'
import { useCallback, useEffect, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { Role } from '@/api/types'
import { Can } from '@/components/auth/Can'
import { useRegisterCommands } from '@/components/layout/commandRegistry'
import { Button } from '@/components/ui/Button'
import { ErrorState } from '@/components/ui/ErrorState'
import { PageHeader } from '@/components/ui/PageHeader'
import { Skeleton } from '@/components/ui/Skeleton'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { usePermissionCatalog, useRoles } from '../api'
import { DeleteRoleDialog } from '../components/roles/DeleteRoleDialog'
import { RoleCard } from '../components/roles/RoleCard'
import { RoleEditorSheet, type RoleEditorTarget } from '../components/roles/RoleEditorSheet'
import { AdminTabs } from '../components/shared/AdminTabs'
import { useCreateParam } from '../hooks/useCreateParam'
import { useDialogState } from '../hooks/useDialogState'
import { useGrantContext } from '../hooks/useGrantContext'

/** System roles first, then by name. */
function compareRoles(a: Role, b: Role): number {
  if (a.is_system !== b.is_system) return a.is_system ? -1 : 1
  return a.name.localeCompare(b.name)
}

/** /admin/roles: permission sets assigned to users. */
export function RolesPage() {
  const { t } = useTranslation('admin')
  const canWrite = usePermission(PERMISSIONS.usersWrite)
  const grant = useGrantContext()
  const roles = useRoles()
  const catalog = usePermissionCatalog()
  const editor = useDialogState<RoleEditorTarget>()
  const deletion = useDialogState<Role>()
  const [createParam, setCreateParam] = useCreateParam()
  const { show: showEditor } = editor

  const sorted = useMemo(() => roles.data?.slice().sort(compareRoles), [roles.data])
  const openCreate = useCallback(
    (template: Role | null = null) => showEditor({ mode: 'create', template }),
    [showEditor],
  )

  // ?create=1 (command palette, links) opens the editor once, then leaves the URL clean.
  useEffect(() => {
    if (!createParam || !canWrite) return
    openCreate()
    setCreateParam(false)
  }, [createParam, canWrite, openCreate, setCreateParam])

  useRegisterCommands(
    useMemo(
      () =>
        canWrite
          ? [
              {
                id: 'admin.roles.add',
                label: t('roles.add'),
                icon: ShieldPlus,
                onSelect: () => openCreate(),
              },
            ]
          : [],
      [canWrite, openCreate, t],
    ),
  )

  // Keep the editor on the freshest copy (user counts, names) after a refetch.
  const target = editor.target
  const liveTarget: RoleEditorTarget | null =
    target?.mode === 'edit'
      ? { mode: 'edit', role: roles.data?.find((r) => r.id === target.role.id) ?? target.role }
      : target

  return (
    <>
      <PageHeader
        title={t('roles.title')}
        description={t('roles.description')}
        actions={
          <Can perm={PERMISSIONS.usersWrite}>
            <Button variant="primary" icon={<ShieldPlus />} onClick={() => openCreate()}>
              {t('roles.add')}
            </Button>
          </Can>
        }
      />
      <AdminTabs />
      {roles.error ? (
        <ErrorState error={roles.error} onRetry={() => void roles.refetch()} />
      ) : (
        <ul
          aria-label={t('roles.title')}
          aria-busy={roles.isPending || undefined}
          className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4"
        >
          {sorted
            ? sorted.map((role) => (
                <li key={role.id} className="flex">
                  <RoleCard
                    role={role}
                    catalog={catalog.data}
                    onOpen={(r) => showEditor({ mode: 'edit', role: r })}
                    onDuplicate={canWrite ? (r) => openCreate(r) : undefined}
                  />
                </li>
              ))
            : Array.from({ length: 3 }, (_, i) => (
                <li key={i}>
                  <Skeleton className="h-44 rounded-lg" />
                </li>
              ))}
        </ul>
      )}

      <RoleEditorSheet
        open={editor.open}
        onOpenChange={editor.onOpenChange}
        target={liveTarget}
        catalog={catalog.data}
        catalogError={catalog.error}
        onRetryCatalog={() => void catalog.refetch()}
        grant={grant}
        canWrite={canWrite}
        onDuplicate={(r) => openCreate(r)}
        onDelete={deletion.show}
      />
      <DeleteRoleDialog
        open={deletion.open}
        onOpenChange={deletion.onOpenChange}
        role={deletion.target}
        onDeleted={() => editor.onOpenChange(false)}
      />
    </>
  )
}
