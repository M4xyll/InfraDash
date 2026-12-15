import { Activity, Boxes, PlugZap } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { MonitorStatus, StatusSummary } from '@/api/types'
import { Can } from '@/components/auth/Can'
import { PERMISSIONS } from '@/lib/permissions'
import { ASSET_STATUSES, MONITOR_STATUSES, statusLabelKey, statusTone } from '@/lib/status'

import { StatusBreakdownCard, type BreakdownItem } from './StatusBreakdownCard'

export interface StatusSummaryCardsProps {
  summary: StatusSummary | undefined
  loading: boolean
  /** Current monitor status filter of the table (legend entries toggle it). */
  monitorStatus: MonitorStatus | null
  onMonitorStatusChange: (status: MonitorStatus | null) => void
}

/** Fleet health at a glance: assets, monitors and agents by state. */
export function StatusSummaryCards({
  summary,
  loading,
  monitorStatus,
  onMonitorStatusChange,
}: StatusSummaryCardsProps) {
  const { t } = useTranslation('monitoring')

  const assets: BreakdownItem[] = ASSET_STATUSES.map((s) => ({
    key: s,
    label: t(statusLabelKey('asset', s)),
    count: summary?.assets[s] ?? 0,
    tone: statusTone('asset', s),
  }))
  const monitors: BreakdownItem[] = MONITOR_STATUSES.map((s) => ({
    key: s,
    label: t(statusLabelKey('monitor', s)),
    count: summary?.monitors[s] ?? 0,
    tone: statusTone('monitor', s),
    selected: monitorStatus === s,
    onSelect: () => onMonitorStatusChange(monitorStatus === s ? null : s),
  }))
  const agents: BreakdownItem[] = [
    {
      key: 'online',
      label: t(statusLabelKey('agent', 'online')),
      count: summary?.agents.online ?? 0,
      tone: 'up',
    },
    {
      key: 'offline',
      label: t(statusLabelKey('agent', 'offline')),
      count: summary?.agents.offline ?? 0,
      tone: 'down',
    },
  ]

  return (
    <div className="grid gap-4 md:grid-cols-3">
      <StatusBreakdownCard
        title={t('summary.assets')}
        icon={<Boxes />}
        total={summary?.assets.total}
        items={assets}
        loading={loading}
      />
      <StatusBreakdownCard
        title={t('summary.monitors')}
        icon={<Activity />}
        total={summary?.monitors.total}
        items={monitors}
        loading={loading}
      />
      <StatusBreakdownCard
        title={t('summary.agents')}
        icon={<PlugZap />}
        total={summary?.agents.total}
        items={agents}
        loading={loading}
        aside={
          <Can perm={PERMISSIONS.agentsRead}>
            <Link
              to="/agents"
              className="rounded-xs text-xs text-fg-subtle transition-colors hover:text-accent-ink"
            >
              {t('summary.manageAgents')}
            </Link>
          </Can>
        }
      />
    </div>
  )
}
