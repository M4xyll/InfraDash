import { Radar } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'

import type { Monitor } from '@/api/types'
import { DataTable, type DataTableColumn } from '@/components/data/DataTable'
import { StatusBadge } from '@/components/data/StatusBadge'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Percent } from '@/components/data/Units'
import { Badge } from '@/components/ui/Badge'
import { EmptyState } from '@/components/ui/EmptyState'
import { EMPTY_VALUE, formatNumber } from '@/lib/format'

/** Monitors attached to the asset with their state, uptime and latency. */
export function MonitorsTable({
  monitors,
  loading,
  error,
  onRetry,
}: {
  monitors: readonly Monitor[] | undefined
  loading: boolean
  error: unknown
  onRetry: () => void
}) {
  const { t } = useTranslation('inventory')
  const navigate = useNavigate()
  const columns = useMemo<DataTableColumn<Monitor>[]>(
    () => [
      {
        id: 'status',
        header: t('columns.status'),
        width: '7rem',
        cell: (m) => <StatusBadge kind="monitor" status={m.status} />,
      },
      {
        id: 'name',
        header: t('monitoring.monitor'),
        cell: (m) => (
          <span className="flex min-w-0 flex-col">
            <Link
              to={`/monitoring/${m.id}`}
              onClick={(e) => e.stopPropagation()}
              className="truncate font-medium text-fg underline-offset-2 hover:text-accent-ink hover:underline"
            >
              {m.name}
            </Link>
            <span className="truncate font-mono text-2xs text-fg-subtle">
              {m.port ? `${m.target}:${m.port}` : m.target}
            </span>
          </span>
        ),
      },
      {
        id: 'type',
        header: t('monitoring.type'),
        hideBelow: 'md',
        cell: (m) => <Badge mono>{m.type.toUpperCase()}</Badge>,
      },
      {
        id: 'uptime',
        header: t('monitoring.uptime24h'),
        align: 'right',
        hideBelow: 'sm',
        cell: (m) => <Percent value={m.uptime_24h} decimals={2} />,
      },
      {
        id: 'uptime7d',
        header: t('monitoring.uptime7d'),
        align: 'right',
        hideBelow: 'lg',
        cell: (m) => <Percent value={m.uptime_7d} decimals={2} />,
      },
      {
        id: 'latency',
        header: t('monitoring.latency'),
        align: 'right',
        hideBelow: 'md',
        cell: (m) =>
          m.last_latency_ms === null ? (
            <span className="text-fg-faint">{EMPTY_VALUE}</span>
          ) : (
            t('monitoring.ms', { value: formatNumber(m.last_latency_ms, { decimals: 0 }) })
          ),
      },
      {
        id: 'checked',
        header: t('monitoring.lastCheck'),
        align: 'right',
        hideBelow: 'xl',
        cell: (m) => <TimeAgo date={m.last_checked_at} fallback={t('common:state.never')} />,
      },
    ],
    [t],
  )
  return (
    <DataTable<Monitor>
      caption={t('monitoring.monitors')}
      columns={columns}
      rows={monitors}
      getRowId={(m) => m.id}
      loading={loading}
      error={error}
      onRetry={onRetry}
      onRowClick={(m) => void navigate(`/monitoring/${m.id}`)}
      skeletonRows={2}
      empty={
        <EmptyState
          size="compact"
          icon={<Radar />}
          title={t('monitoring.emptyTitle')}
          description={t('monitoring.emptyDescription')}
        />
      }
    />
  )
}
