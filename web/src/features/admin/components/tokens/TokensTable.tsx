import { Ban, KeyRound, MonitorPlay, Plus } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { ApiToken, Permission } from '@/api/types'
import { DataTable, type DataTableColumn } from '@/components/data/DataTable'
import { StatusBadge } from '@/components/data/StatusBadge'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Badge } from '@/components/ui/Badge'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { IconButton } from '@/components/ui/IconButton'
import { formatDate } from '@/lib/format'
import { useNow } from '@/lib/hooks/useNow'

import { compareTokens, tokenState } from '../../lib/tokens'
import { PermissionSummaryBadge } from '../shared/PermissionSummaryBadge'

export interface TokensTableProps {
  tokens: readonly ApiToken[] | undefined
  catalog: readonly Permission[] | undefined
  loading: boolean
  error: unknown
  onRetry: () => void
  /** Show the owner column (all-users view). */
  showOwner: boolean
  /** True when the caller may revoke this token (owner, or users:write). */
  canRevoke: (token: ApiToken) => boolean
  onRevoke: (token: ApiToken) => void
  /** Empty-state call to action; omitted when the caller cannot create tokens. */
  onCreate?: () => void
  caption: string
  className?: string
}

/** API and kiosk tokens: state first, then newest. */
export function TokensTable({
  tokens,
  catalog,
  loading,
  error,
  onRetry,
  showOwner,
  canRevoke,
  onRevoke,
  onCreate,
  caption,
  className,
}: TokensTableProps) {
  const { t } = useTranslation('admin')
  const now = useNow(60_000)
  const rows = useMemo(
    () => tokens?.slice().sort((a, b) => compareTokens(a, b, now)),
    [tokens, now],
  )

  const columns = useMemo(() => {
    const list: DataTableColumn<ApiToken>[] = [
      {
        id: 'name',
        header: t('tokens.columns.name'),
        sortValue: (tk) => tk.name.toLowerCase(),
        cell: (tk) => (
          // Capped and wrapping on phones so the state and revoke columns stay in view.
          <span className="flex max-w-44 min-w-0 flex-wrap items-center gap-x-2 gap-y-1 sm:max-w-80">
            <span className="max-w-full truncate font-medium text-fg" title={tk.name}>
              {tk.name}
            </span>
            {tk.kind === 'kiosk' ? (
              <Badge tone="maintenance" variant="outline" icon={<MonitorPlay />}>
                {t('tokens.kind.kiosk')}
              </Badge>
            ) : (
              <Badge tone="neutral" variant="outline" icon={<KeyRound />}>
                {t('tokens.kind.api')}
              </Badge>
            )}
          </span>
        ),
      },
    ]
    if (showOwner) {
      list.push({
        id: 'owner',
        header: t('tokens.columns.owner'),
        sortValue: (tk) => tk.user.username,
        hideBelow: 'sm',
        cell: (tk) => <span className="font-mono text-xs text-fg-muted">{tk.user.username}</span>,
      })
    }
    list.push(
      {
        id: 'permissions',
        header: t('tokens.columns.permissions'),
        hideBelow: 'md',
        cell: (tk) => <PermissionSummaryBadge permissions={tk.permissions} catalog={catalog} />,
      },
      {
        id: 'prefix',
        header: t('tokens.columns.prefix'),
        hideBelow: 'lg',
        cell: (tk) => <code className="font-mono text-xs text-fg-muted">{tk.token_prefix}…</code>,
      },
      {
        id: 'last_used',
        header: t('tokens.columns.lastUsed'),
        sortValue: (tk) => tk.last_used_at ?? '',
        hideBelow: 'lg',
        cell: (tk) => (
          <span className="flex flex-col">
            <TimeAgo date={tk.last_used_at} fallback={t('tokens.neverUsed')} />
            {tk.last_used_ip ? (
              <span className="font-mono text-2xs text-fg-subtle">{tk.last_used_ip}</span>
            ) : null}
          </span>
        ),
      },
      {
        id: 'expires',
        header: t('tokens.columns.expires'),
        sortValue: (tk) => tk.expires_at ?? '9999',
        hideBelow: 'xl',
        cell: (tk) =>
          tk.expires_at ? (
            <span className="whitespace-nowrap">{formatDate(tk.expires_at)}</span>
          ) : (
            <span className="text-fg-subtle">{t('tokens.noExpiry')}</span>
          ),
      },
      {
        id: 'state',
        header: t('tokens.columns.state'),
        cell: (tk) => <StatusBadge kind="token" status={tokenState(tk, now)} />,
      },
      {
        id: 'actions',
        header: <span className="sr-only">{t('tokens.columns.actions')}</span>,
        align: 'right',
        width: '3.5rem',
        cell: (tk) =>
          tokenState(tk, now) === 'active' && canRevoke(tk) ? (
            <IconButton
              size="sm"
              icon={<Ban />}
              label={t('tokens.revoke.label', { name: tk.name })}
              onClick={() => onRevoke(tk)}
              className="hover:not-disabled:text-down"
            />
          ) : null,
      },
    )
    return list
  }, [t, showOwner, catalog, now, canRevoke, onRevoke])

  return (
    <DataTable
      caption={caption}
      columns={columns}
      rows={rows}
      getRowId={(tk) => tk.id}
      loading={loading}
      error={error}
      onRetry={onRetry}
      clientSort
      rowClassName={(tk) => (tokenState(tk, now) === 'active' ? undefined : 'text-fg-subtle')}
      className={className}
      empty={
        <EmptyState
          size="compact"
          icon={<KeyRound />}
          title={t('tokens.empty.title')}
          description={t('tokens.empty.description')}
          action={
            onCreate ? (
              <Button size="sm" variant="primary" icon={<Plus />} onClick={onCreate}>
                {t('tokens.add')}
              </Button>
            ) : undefined
          }
        />
      }
    />
  )
}
