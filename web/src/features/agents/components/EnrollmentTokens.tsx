import { Ban, KeyRound } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { EnrollmentToken } from '@/api/types'
import { DataTable, type DataTableColumn } from '@/components/data/DataTable'
import { StatusBadge } from '@/components/data/StatusBadge'
import { TimeAgo } from '@/components/data/TimeAgo'
import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { EmptyState } from '@/components/ui/EmptyState'
import { IconButton } from '@/components/ui/IconButton'
import { Progress } from '@/components/ui/Progress'
import { SectionHeader } from '@/components/ui/SectionHeader'
import { Switch } from '@/components/ui/Switch'
import { notify } from '@/components/ui/toast'
import { formatDateTime } from '@/lib/format'

import { useEnrollmentTokens, useRevokeEnrollmentToken } from '../api'
import { sortTokens } from '../lib/agentState'

import { TokenTarget } from './TokenTarget'

/** Enrollment tokens: state, uses, expiry, target, with revocation. */
export function EnrollmentTokens({ canWrite }: { canWrite: boolean }) {
  const { t } = useTranslation('agents')
  const [showInactive, setShowInactive] = useState(false)
  const tokens = useEnrollmentTokens(showInactive)
  const revoke = useRevokeEnrollmentToken()
  const [revoking, setRevoking] = useState<EnrollmentToken | null>(null)
  const rows = useMemo(() => (tokens.data ? sortTokens(tokens.data) : undefined), [tokens.data])

  const columns = useMemo<DataTableColumn<EnrollmentToken>[]>(
    () => [
      {
        id: 'token',
        header: t('tokens.token'),
        cell: (tk) => (
          <div className="flex min-w-0 flex-col">
            <span className="truncate font-medium text-fg">{tk.name || t('tokens.unnamed')}</span>
            <span className="font-mono text-[0.7rem] text-fg-subtle">{tk.token_prefix}…</span>
          </div>
        ),
      },
      {
        id: 'target',
        header: t('tokens.target'),
        hideBelow: 'md',
        cell: (tk) => <TokenTarget token={tk} />,
      },
      {
        id: 'state',
        header: t('tokens.state'),
        cell: (tk) => <StatusBadge kind="token" status={tk.state} />,
      },
      {
        id: 'uses',
        header: t('tokens.uses'),
        hideBelow: 'sm',
        cell: (tk) => (
          <div className="flex w-24 flex-col gap-1">
            <span className="numeric text-xs text-fg-muted">
              {t('tokens.usesValue', { used: tk.use_count, max: tk.max_uses })}
            </span>
            <Progress
              size="xs"
              value={(tk.use_count / Math.max(1, tk.max_uses)) * 100}
              tone={tk.state === 'active' ? 'accent' : 'neutral'}
              aria-label={t('tokens.usesValue', { used: tk.use_count, max: tk.max_uses })}
            />
          </div>
        ),
      },
      {
        id: 'expires',
        header: t('tokens.expires'),
        hideBelow: 'lg',
        cell: (tk) =>
          tk.revoked_at ? (
            <span className="text-xs text-fg-subtle">
              {t('tokens.revokedAt', { date: formatDateTime(tk.revoked_at) })}
            </span>
          ) : (
            <TimeAgo date={tk.expires_at} className="text-fg-muted" />
          ),
      },
      {
        id: 'created',
        header: t('tokens.created'),
        hideBelow: 'xl',
        cell: (tk) => <TimeAgo date={tk.created_at} className="text-fg-muted" />,
      },
      {
        id: 'actions',
        header: <span className="sr-only">{t('table.actions')}</span>,
        align: 'right',
        width: '3rem',
        cell: (tk) =>
          canWrite && tk.state === 'active' ? (
            <IconButton
              size="sm"
              icon={<Ban />}
              label={t('tokens.revoke')}
              onClick={() => setRevoking(tk)}
            />
          ) : null,
      },
    ],
    [t, canWrite],
  )

  return (
    <section aria-labelledby="tokens-title">
      <SectionHeader
        className="flex-wrap"
        title={<span id="tokens-title">{t('tokens.title')}</span>}
        description={t('tokens.description')}
        actions={
          <Switch
            size="sm"
            checked={showInactive}
            onCheckedChange={setShowInactive}
            label={t('tokens.showInactive')}
            className="items-center gap-2.5"
          />
        }
      />
      <DataTable
        caption={t('tokens.title')}
        columns={columns}
        rows={rows}
        getRowId={(tk) => tk.id}
        loading={tokens.isPending}
        error={tokens.error}
        onRetry={() => void tokens.refetch()}
        skeletonRows={3}
        density="compact"
        rowClassName={(tk) => (tk.state === 'active' ? undefined : 'opacity-70')}
        empty={
          <EmptyState
            size="compact"
            icon={<KeyRound />}
            title={showInactive ? t('tokens.emptyAll') : t('tokens.emptyActive')}
            description={t('tokens.emptyDescription')}
          />
        }
      />
      <ConfirmDialog
        open={revoking !== null}
        onOpenChange={(open) => !open && setRevoking(null)}
        title={t('tokens.revokeTitle')}
        description={t('tokens.revokeDescription', {
          name: revoking?.name || revoking?.token_prefix || '',
        })}
        confirmLabel={t('tokens.revoke')}
        onConfirm={async () => {
          if (!revoking) return
          await revoke.mutateAsync(revoking.id)
          notify.success(t('toast.tokenRevoked'))
        }}
      />
    </section>
  )
}
