import { useMemo, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import type { Agent } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import { DataTable, type DataTableColumn } from '@/components/data/DataTable'
import { IPAddress } from '@/components/data/IPAddress'
import type { PaginationProps } from '@/components/data/Pagination'
import { StatusBadge } from '@/components/data/StatusBadge'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Badge } from '@/components/ui/Badge'
import { EMPTY_VALUE, formatDuration } from '@/lib/format'

import { agentConnection } from '../lib/agentState'
import { isNewerVersion } from '@/features/updates/lib/version'
import { useServerVersion } from '@/features/updates/api'

import { AgentRowActions } from './AgentRowActions'
import { CapabilityBadges } from './CapabilityBadges'

export interface AgentsTableProps {
  agents: readonly Agent[] | undefined
  loading: boolean
  error: unknown
  onRetry: () => void
  pagination: PaginationProps
  canWrite: boolean
  empty: ReactNode
  onEdit: (agent: Agent) => void
  onRevoke: (agent: Agent) => void
  onDelete: (agent: Agent) => void
}

/** Agents with their connection, host facts and reporting settings. */
export function AgentsTable({
  agents,
  loading,
  error,
  onRetry,
  pagination,
  canWrite,
  empty,
  onEdit,
  onRevoke,
  onDelete,
}: AgentsTableProps) {
  const { t } = useTranslation('agents')
  // The server version is what a fresh agent install would run: an agent
  // reporting an older one can be self-updated.
  const { data: serverVersion } = useServerVersion()
  const columns = useMemo<DataTableColumn<Agent>[]>(
    () => [
      {
        id: 'status',
        header: t('table.status'),
        width: '7.5rem',
        sortValue: (a) => ['online', 'offline', 'revoked'].indexOf(agentConnection(a)),
        cell: (a) => <StatusBadge kind="agent" status={agentConnection(a)} />,
      },
      {
        id: 'asset',
        header: t('table.asset'),
        sortValue: (a) => a.asset.name.toLowerCase(),
        cell: (a) => (
          <div className="flex min-w-0 flex-col">
            <AssetLink asset={a.asset} />
            <span className="truncate font-mono text-[0.7rem] text-fg-subtle lg:hidden">
              {a.hostname || EMPTY_VALUE}
            </span>
          </div>
        ),
      },
      {
        id: 'hostname',
        header: t('table.hostname'),
        hideBelow: 'lg',
        sortValue: (a) => a.hostname.toLowerCase(),
        cell: (a) => (
          <span
            title={a.hostname || undefined}
            className="block max-w-56 truncate font-mono text-[0.78rem] text-fg-muted"
          >
            {a.hostname || EMPTY_VALUE}
          </span>
        ),
      },
      {
        id: 'version',
        header: t('table.version'),
        hideBelow: 'md',
        sortValue: (a) => a.version,
        cell: (a) =>
          a.version ? (
            <span className="inline-flex items-center gap-1.5">
              <Badge mono variant="outline">
                {a.version}
              </Badge>
              {serverVersion?.version && isNewerVersion(a.version, serverVersion.version) ? (
                <Badge tone="accent">{t('table.updateAvailable')}</Badge>
              ) : null}
            </span>
          ) : (
            <span className="text-fg-faint">{EMPTY_VALUE}</span>
          ),
      },
      {
        id: 'platform',
        header: t('table.platform'),
        hideBelow: 'xl',
        sortValue: (a) => `${a.os}/${a.arch}`,
        cell: (a) => (
          <span className="font-mono text-[0.75rem] text-fg-muted">
            {a.os || a.arch ? `${a.os || '?'}/${a.arch || '?'}` : EMPTY_VALUE}
          </span>
        ),
      },
      {
        id: 'capabilities',
        header: t('table.capabilities'),
        hideBelow: 'lg',
        // Column widths are only hints in an auto-layout table: a minimum width on
        // the badges keeps two side by side instead of one per line.
        cell: (a) => <CapabilityBadges capabilities={a.capabilities} className="min-w-42" />,
      },
      {
        id: 'interval',
        header: t('table.interval'),
        hideBelow: 'xl',
        align: 'right',
        sortValue: (a) => a.report_interval_seconds,
        cell: (a) => (
          <span className="text-fg-muted">{formatDuration(a.report_interval_seconds)}</span>
        ),
      },
      {
        id: 'last_seen',
        header: t('table.lastSeen'),
        hideBelow: 'sm',
        sortValue: (a) => a.last_seen_at ?? '',
        cell: (a) => (
          <TimeAgo date={a.last_seen_at} fallback={t('table.never')} className="text-fg-muted" />
        ),
      },
      {
        id: 'last_ip',
        header: t('table.lastIp'),
        hideBelow: 'xl',
        cell: (a) => <IPAddress value={a.last_ip} />,
      },
      {
        id: 'actions',
        header: <span className="sr-only">{t('table.actions')}</span>,
        align: 'right',
        width: '3rem',
        cell: (a) => (
          <AgentRowActions
            agent={a}
            canWrite={canWrite}
            onEdit={onEdit}
            onRevoke={onRevoke}
            onDelete={onDelete}
          />
        ),
      },
    ],
    [t, canWrite, onEdit, onRevoke, onDelete, serverVersion],
  )

  return (
    <DataTable
      caption={t('table.caption')}
      columns={columns}
      rows={agents}
      getRowId={(a) => a.id}
      loading={loading}
      error={error}
      onRetry={onRetry}
      clientSort
      pagination={pagination}
      empty={empty}
      rowClassName={(a) => (a.status === 'revoked' ? 'opacity-65' : undefined)}
    />
  )
}
