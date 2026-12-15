import { ShieldCheck, UserPlus, Users } from 'lucide-react'
import { useCallback, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { Role, User } from '@/api/types'
import { DataTable, type DataTableColumn } from '@/components/data/DataTable'
import type { PaginationProps } from '@/components/data/Pagination'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Badge } from '@/components/ui/Badge'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'

import { UserIdentity } from './UserIdentity'
import { UserRowActions } from './UserRowActions'
import type { UserAction } from './userActions'

export interface UsersTableProps {
  users: readonly User[] | undefined
  roles: readonly Role[] | undefined
  loading: boolean
  error: unknown
  onRetry: () => void
  sort: string | undefined
  onSortChange: (sort: string) => void
  pagination: PaginationProps
  selfId: string | undefined
  canWrite: boolean
  /** True when the caller may manage accounts holding `perms`. */
  canGrant: (perms: readonly string[]) => boolean
  isFiltered: boolean
  onClearFilters: () => void
  onCreate: () => void
  onAction: (action: UserAction, user: User) => void
}

/** Accounts table: identity, role, state, 2FA, last sign-in and row actions. */
export function UsersTable({
  users,
  roles,
  loading,
  error,
  onRetry,
  sort,
  onSortChange,
  pagination,
  selfId,
  canWrite,
  canGrant,
  isFiltered,
  onClearFilters,
  onCreate,
  onAction,
}: UsersTableProps) {
  const { t } = useTranslation('admin')

  const rolePerms = useMemo(() => new Map(roles?.map((r) => [r.id, r.permissions])), [roles])
  const manageable = useCallback(
    // Roles still loading: let the server decide.
    (u: User) => !roles || canGrant(rolePerms.get(u.role.id) ?? []),
    [roles, rolePerms, canGrant],
  )

  const columns = useMemo(() => {
    const list: DataTableColumn<User>[] = [
      {
        id: 'user',
        header: t('users.columns.user'),
        sortKey: 'username',
        cell: (u) => <UserIdentity user={u} isSelf={u.id === selfId} />,
      },
      {
        id: 'email',
        header: t('users.columns.email'),
        sortKey: 'email',
        hideBelow: 'md',
        cell: (u) => <span className="block max-w-64 truncate text-fg-muted">{u.email}</span>,
      },
      {
        id: 'role',
        header: t('users.columns.role'),
        cell: (u) => (
          <Badge tone={rolePerms.get(u.role.id)?.includes('*') ? 'accent' : 'neutral'}>
            {u.role.name}
          </Badge>
        ),
      },
      {
        id: 'state',
        header: t('users.columns.state'),
        hideBelow: 'sm',
        cell: (u) =>
          u.is_active ? (
            <Badge tone="up" dot>
              {t('users.state.active')}
            </Badge>
          ) : (
            <Badge tone="neutral" dot>
              {t('users.state.inactive')}
            </Badge>
          ),
      },
      {
        id: 'totp',
        header: t('users.columns.twoFactor'),
        hideBelow: 'lg',
        cell: (u) =>
          u.totp_enabled ? (
            <Badge tone="up" variant="outline" icon={<ShieldCheck />}>
              {t('users.twoFactor.on')}
            </Badge>
          ) : (
            <span className="text-xs text-fg-subtle">{t('users.twoFactor.off')}</span>
          ),
      },
      {
        id: 'last_login',
        header: t('users.columns.lastLogin'),
        sortKey: 'last_login_at',
        hideBelow: 'lg',
        cell: (u) => (
          <TimeAgo date={u.last_login_at} fallback={t('users.neverSignedIn')} className="text-sm" />
        ),
      },
    ]
    if (canWrite) {
      list.push({
        id: 'actions',
        header: <span className="sr-only">{t('users.columns.actions')}</span>,
        align: 'right',
        width: '3.5rem',
        cell: (u) => (
          <UserRowActions
            user={u}
            isSelf={u.id === selfId}
            manageable={manageable(u)}
            onAction={onAction}
          />
        ),
      })
    }
    return list
  }, [t, rolePerms, manageable, selfId, canWrite, onAction])

  return (
    <DataTable
      caption={t('users.title')}
      columns={columns}
      rows={users}
      getRowId={(u) => u.id}
      loading={loading}
      error={error}
      onRetry={onRetry}
      sort={sort}
      onSortChange={onSortChange}
      pagination={pagination}
      onRowClick={canWrite ? (u) => manageable(u) && onAction('edit', u) : undefined}
      empty={
        isFiltered ? (
          <EmptyState
            size="compact"
            icon={<Users />}
            title={t('users.empty.filteredTitle')}
            description={t('users.empty.filteredDescription')}
            action={
              <Button size="sm" onClick={onClearFilters}>
                {t('common:filters.clearAll')}
              </Button>
            }
          />
        ) : (
          <EmptyState
            size="compact"
            icon={<Users />}
            title={t('users.empty.title')}
            description={t('users.empty.description')}
            action={
              canWrite ? (
                <Button size="sm" variant="primary" icon={<UserPlus />} onClick={onCreate}>
                  {t('users.add')}
                </Button>
              ) : undefined
            }
          />
        )
      }
    />
  )
}
