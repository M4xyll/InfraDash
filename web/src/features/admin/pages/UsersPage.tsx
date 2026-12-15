import { UserPlus } from 'lucide-react'
import { useCallback, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { User } from '@/api/types'
import { Can } from '@/components/auth/Can'
import { useListParams } from '@/components/data/useListParams'
import { useRegisterCommands } from '@/components/layout/commandRegistry'
import { Button } from '@/components/ui/Button'
import { PageHeader } from '@/components/ui/PageHeader'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useRoles, useUsers } from '../api'
import { AdminTabs } from '../components/shared/AdminTabs'
import { ResetPasswordDialog } from '../components/users/ResetPasswordDialog'
import { UserConfirmDialog, type UserConfirmAction } from '../components/users/UserConfirmDialog'
import { UserFilters } from '../components/users/UserFilters'
import { UserFormSheet } from '../components/users/UserFormSheet'
import { UsersTable } from '../components/users/UsersTable'
import type { UserAction, UserDialogState } from '../components/users/userActions'
import { useCreateParam } from '../hooks/useCreateParam'
import { useDialogState } from '../hooks/useDialogState'
import { useGrantContext } from '../hooks/useGrantContext'
import { parseUserSort } from '../lib/userSort'

/** /admin/users: accounts, their roles and their access. */
export function UsersPage() {
  const { t } = useTranslation('admin')
  const canWrite = usePermission(PERMISSIONS.usersWrite)
  const { me, canGrant } = useGrantContext()
  const list = useListParams({ defaultSort: 'username', filters: ['role_id', 'is_active'] })
  const { q, sort, limit, offset, role_id, is_active } = list.params
  const users = useUsers(
    useMemo(
      () => ({
        q,
        sort: parseUserSort(sort),
        limit,
        offset,
        role_id,
        is_active: is_active === 'true' ? true : is_active === 'false' ? false : undefined,
      }),
      [q, sort, limit, offset, role_id, is_active],
    ),
  )
  const roles = useRoles()
  const [createOpen, setCreateOpen] = useCreateParam()
  const dialog = useDialogState<UserDialogState>()

  const { show } = dialog
  const onAction = useCallback((action: UserAction, user: User) => show({ action, user }), [show])

  useRegisterCommands(
    useMemo(
      () =>
        canWrite
          ? [
              {
                id: 'admin.users.add',
                label: t('users.add'),
                icon: UserPlus,
                onSelect: () => setCreateOpen(true),
              },
            ]
          : [],
      [canWrite, setCreateOpen, t],
    ),
  )

  const target = dialog.target
  const sheetUser = target?.action === 'edit' ? target.user : null
  const confirmAction: UserConfirmAction | null =
    target && target.action !== 'edit' && target.action !== 'resetPassword' ? target.action : null

  return (
    <>
      <PageHeader
        title={t('users.title')}
        description={t('users.description')}
        actions={
          <Can perm={PERMISSIONS.usersWrite}>
            <Button variant="primary" icon={<UserPlus />} onClick={() => setCreateOpen(true)}>
              {t('users.add')}
            </Button>
          </Can>
        }
      />
      <AdminTabs />
      <UserFilters list={list} roles={roles.data} />
      <UsersTable
        users={users.data?.items}
        roles={roles.data}
        loading={users.isFetching}
        error={users.error}
        onRetry={() => void users.refetch()}
        sort={list.sort}
        onSortChange={list.setSort}
        pagination={{
          total: users.data?.total ?? 0,
          limit: list.limit,
          offset: list.offset,
          onOffsetChange: list.setOffset,
          onLimitChange: list.setLimit,
        }}
        selfId={me?.user.id}
        canWrite={canWrite}
        canGrant={canGrant}
        isFiltered={list.isFiltered}
        onClearFilters={list.clearFilters}
        onCreate={() => setCreateOpen(true)}
        onAction={onAction}
      />

      {canWrite ? (
        <>
          <UserFormSheet
            open={createOpen}
            onOpenChange={setCreateOpen}
            user={null}
            roles={roles.data}
            rolesLoading={roles.isPending}
            selfId={me?.user.id}
            canGrant={canGrant}
          />
          <UserFormSheet
            open={dialog.open && target?.action === 'edit'}
            onOpenChange={dialog.onOpenChange}
            user={sheetUser}
            roles={roles.data}
            rolesLoading={roles.isPending}
            selfId={me?.user.id}
            canGrant={canGrant}
          />
          <ResetPasswordDialog
            open={dialog.open && target?.action === 'resetPassword'}
            onOpenChange={dialog.onOpenChange}
            user={target?.user ?? null}
          />
          {confirmAction ? (
            <UserConfirmDialog
              open={dialog.open}
              onOpenChange={dialog.onOpenChange}
              action={confirmAction}
              user={target?.user ?? null}
            />
          ) : null}
        </>
      ) : null}
    </>
  )
}
