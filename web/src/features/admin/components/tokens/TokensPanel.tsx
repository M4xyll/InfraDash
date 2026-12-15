import { useCallback } from 'react'
import { useTranslation } from 'react-i18next'

import type { ApiToken } from '@/api/types'
import { Toolbar } from '@/components/ui/Toolbar'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useAllTokens, usePermissionCatalog, useTokens, useUserDirectory } from '../../api'
import { useDialogState } from '../../hooks/useDialogState'
import { useGrantContext } from '../../hooks/useGrantContext'
import { CreateTokenDialog } from './CreateTokenDialog'
import { RevokeTokenDialog } from './RevokeTokenDialog'
import { TokenOwnerSelect, type TokenOwner } from './TokenOwnerSelect'
import { TokensTable } from './TokensTable'

export interface TokensPanelProps {
  /** 'manage' adds the owner filter for users:read holders; 'own' is the profile view. */
  scope: 'manage' | 'own'
  /** Owner filter (manage scope); ignored for 'own'. */
  owner?: TokenOwner
  onOwnerChange?: (owner: TokenOwner) => void
  createOpen: boolean
  onCreateOpenChange: (open: boolean) => void
  /** API tokens cannot create tokens: hide creation for bearer sessions. */
  canCreate: boolean
  className?: string
}

/** Tokens table with the owner filter, creation and revocation dialogs. */
export function TokensPanel({
  scope,
  owner = 'me',
  onOwnerChange,
  createOpen,
  onCreateOpenChange,
  canCreate,
  className,
}: TokensPanelProps) {
  const { t } = useTranslation('admin')
  const grant = useGrantContext()
  const canReadUsers = usePermission(PERMISSIONS.usersRead)
  const canWriteUsers = usePermission(PERMISSIONS.usersWrite)
  const selfId = grant.me?.user.id
  const manage = scope === 'manage' && canReadUsers
  const effectiveOwner: TokenOwner = manage ? owner : 'me'

  const catalog = usePermissionCatalog()
  const directory = useUserDirectory(manage)
  const single = useTokens(
    effectiveOwner === 'me' ? null : effectiveOwner,
    effectiveOwner !== 'all',
  )
  const all = useAllTokens(directory.data?.items, effectiveOwner === 'all')
  const view =
    effectiveOwner === 'all'
      ? {
          tokens: all.tokens,
          loading: all.isFetching || directory.isFetching,
          error: directory.error ?? all.error,
          retry: () => {
            void directory.refetch()
            all.refetch()
          },
        }
      : {
          tokens: single.data,
          loading: single.isFetching,
          error: single.error,
          retry: () => void single.refetch(),
        }

  const revoke = useDialogState<ApiToken>()
  const canRevoke = useCallback(
    (token: ApiToken) => token.user.id === selfId || canWriteUsers,
    [selfId, canWriteUsers],
  )

  return (
    <div className={className}>
      {manage && onOwnerChange ? (
        <Toolbar aria-label={t('tokens.owner.label')}>
          <TokenOwnerSelect
            value={owner}
            onChange={onOwnerChange}
            users={directory.data?.items}
            selfId={selfId}
          />
        </Toolbar>
      ) : null}
      <TokensTable
        caption={t('tokens.title')}
        tokens={view.tokens}
        catalog={catalog.data}
        loading={view.loading}
        error={view.error}
        onRetry={view.retry}
        showOwner={effectiveOwner === 'all'}
        canRevoke={canRevoke}
        onRevoke={revoke.show}
        onCreate={canCreate ? () => onCreateOpenChange(true) : undefined}
      />
      <RevokeTokenDialog
        open={revoke.open}
        onOpenChange={revoke.onOpenChange}
        token={revoke.target}
      />
      {canCreate ? (
        <CreateTokenDialog
          open={createOpen}
          onOpenChange={onCreateOpenChange}
          catalog={catalog.data}
          grant={grant}
        />
      ) : null}
    </div>
  )
}
