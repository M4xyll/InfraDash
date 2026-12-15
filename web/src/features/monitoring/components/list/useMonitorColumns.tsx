import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { Monitor } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import type { DataTableColumn } from '@/components/data/DataTable'
import { StatusBadge } from '@/components/data/StatusBadge'
import { StatusDot } from '@/components/data/StatusDot'
import { TimeAgo } from '@/components/data/TimeAgo'
import { EMPTY_VALUE } from '@/lib/format'
import { statusLabelKey } from '@/lib/status'

import { formatLatency, monitorEndpoint } from '../../lib/format'
import { CheckNowButton } from '../CheckNowButton'
import { MonitorActionsMenu } from '../MonitorActionsMenu'
import { MonitorEnabledSwitch } from '../MonitorEnabledSwitch'
import { MonitorTypeBadge } from '../MonitorTypeBadge'
import { UptimeValue } from '../UptimeValue'

export interface MonitorColumnsOptions {
  canWrite: boolean
  onEdit: (monitor: Monitor) => void
  onDelete: (monitor: Monitor) => void
}

/**
 * Columns of the monitors table (memoised: rebuilding them re-renders every
 * row). Related values share a cell (name + target, latency + last check,
 * uptime 24 h + 7 d) so the switch and actions stay visible from a laptop
 * width up without horizontal scrolling.
 */
export function useMonitorColumns({
  canWrite,
  onEdit,
  onDelete,
}: MonitorColumnsOptions): DataTableColumn<Monitor>[] {
  const { t } = useTranslation('monitoring')
  return useMemo(() => {
    const columns: DataTableColumn<Monitor>[] = [
      {
        id: 'status',
        header: t('table.status'),
        width: '7rem',
        cell: (m) => <StatusBadge kind="monitor" status={m.status} />,
        sortValue: (m) => m.status,
        hideBelow: 'sm',
      },
      {
        id: 'name',
        header: t('table.name'),
        // Takes the remaining width; inline-size containment lets long names
        // and URLs truncate instead of widening the table.
        width: '100%',
        cell: (m) => (
          <div className="flex min-w-24 flex-col gap-0.5 [contain:inline-size]">
            <span className="flex min-w-0 items-center gap-1.5">
              {/* Phones have no status column: the dot (with its label) stands in. */}
              <StatusDot kind="monitor" status={m.status} size="sm" className="sm:hidden" />
              <span className="sr-only sm:hidden">{t(statusLabelKey('monitor', m.status))}</span>
              <Link
                to={`/monitoring/${m.id}`}
                onClick={(e) => e.stopPropagation()}
                title={m.name}
                className="truncate font-medium text-fg underline-offset-2 hover:text-accent-ink hover:underline"
              >
                {m.name}
              </Link>
            </span>
            <span className="flex min-w-0 items-center gap-1.5 text-2xs text-fg-subtle">
              <span className="truncate font-mono" title={monitorEndpoint(m)}>
                {monitorEndpoint(m)}
              </span>
              {/* The asset column only exists on wide screens. */}
              {m.asset ? (
                <span className="flex min-w-0 shrink-0 items-center gap-1.5 xl:hidden">
                  <span aria-hidden className="text-fg-faint">
                    ·
                  </span>
                  <AssetLink asset={m.asset} status={false} className="max-w-40 text-2xs" />
                </span>
              ) : null}
            </span>
          </div>
        ),
        sortValue: (m) => m.name.toLowerCase(),
      },
      {
        id: 'type',
        header: t('table.type'),
        width: '6rem',
        cell: (m) => <MonitorTypeBadge type={m.type} />,
        sortValue: (m) => m.type,
        hideBelow: 'md',
      },
      {
        id: 'asset',
        header: t('table.asset'),
        cell: (m) =>
          m.asset ? (
            <AssetLink asset={m.asset} className="max-w-44" />
          ) : (
            <span className="text-fg-faint">{EMPTY_VALUE}</span>
          ),
        sortValue: (m) => m.asset?.name.toLowerCase(),
        hideBelow: 'xl',
      },
      {
        id: 'latency',
        header: t('table.latency'),
        align: 'right',
        cell: (m) => (
          <div className="flex flex-col items-end gap-0.5">
            <span className={m.last_latency_ms === null ? 'text-fg-faint' : 'numeric'}>
              {formatLatency(m.last_latency_ms)}
            </span>
            <span className="text-2xs text-fg-subtle">
              <span className="sr-only">{t('table.lastCheck')} </span>
              <TimeAgo date={m.last_checked_at} fallback={t('table.never')} />
            </span>
          </div>
        ),
        sortValue: (m) => m.last_latency_ms,
        hideBelow: 'sm',
      },
      {
        id: 'uptime',
        header: t('table.uptime'),
        align: 'right',
        width: '8rem',
        cell: (m) => (
          <dl className="grid grid-cols-[auto_auto] items-baseline justify-end gap-x-2 gap-y-0.5 whitespace-nowrap">
            <dt className="text-2xs text-fg-subtle">{t('table.period24h')}</dt>
            <dd>
              <UptimeValue value={m.uptime_24h} />
            </dd>
            <dt className="text-2xs text-fg-subtle">{t('table.period7d')}</dt>
            <dd>
              <UptimeValue value={m.uptime_7d} className="text-xs" />
            </dd>
          </dl>
        ),
        sortValue: (m) => m.uptime_24h,
        hideBelow: 'lg',
      },
      {
        id: 'enabled',
        header: t('table.enabled'),
        align: 'center',
        width: '5rem',
        cell: (m) => <MonitorEnabledSwitch monitor={m} />,
        sortValue: (m) => m.enabled,
      },
    ]
    if (canWrite) {
      columns.push({
        id: 'actions',
        header: <span className="sr-only">{t('table.actions')}</span>,
        align: 'right',
        cell: (m) => (
          <div className="flex items-center justify-end gap-1">
            <CheckNowButton monitorId={m.id} monitorName={m.name} variant="icon" />
            <MonitorActionsMenu monitor={m} onEdit={onEdit} onDelete={onDelete} />
          </div>
        ),
      })
    }
    return columns
  }, [t, canWrite, onEdit, onDelete])
}
