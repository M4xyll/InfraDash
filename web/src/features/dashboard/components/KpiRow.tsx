import {
  DatabaseBackup,
  HardDrive,
  Network,
  RadioTower,
  ShieldAlert,
  ShieldCheck,
  TriangleAlert,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { usePublicSettings } from '@/api/hooks/usePublicSettings'
import type { Overview } from '@/api/types'
import { StatTile } from '@/components/data/StatTile'
import { formatBytes, formatNumber, formatPercent } from '@/lib/format'
import { useFeatures } from '@/lib/hooks/useFeatures'
import { PERMISSIONS } from '@/lib/permissions'

import { useLinkIf } from '../hooks/useLinkIf'
import { parseCount, thresholdTone } from '../lib/capacity'
import type { FleetSummary } from '../lib/fleet'
import { AssetsTile } from './AssetsTile'
import { BandwidthTile } from './BandwidthTile'

const DEFAULT_STORAGE_WARN = 85
const DEFAULT_BANDWIDTH_WARN = 80
/** IPAM has no configurable threshold: subnets past 80% are worth a look. */
const IPAM_WARN = 80

export interface KpiRowProps {
  overview: Overview | undefined
  fleet: FleetSummary | null
}

/**
 * The headline numbers (eight with every module on), each linking to its
 * page when permitted. Switched-off modules drop their tile.
 */
export function KpiRow({ overview: o, fleet }: KpiRowProps) {
  const { t } = useTranslation('dashboard')
  const { enabled } = useFeatures()
  const { data: settings } = usePublicSettings()
  const storageWarn = settings?.['alerts.storage_warn_pct'] ?? DEFAULT_STORAGE_WARN
  const bandwidthWarn = settings?.['alerts.bandwidth_warn_pct'] ?? DEFAULT_BANDWIDTH_WARN
  const links = {
    monitoring: useLinkIf(PERMISSIONS.monitoringRead, '/monitoring'),
    bandwidth: useLinkIf(PERMISSIONS.metricsRead, '/bandwidth'),
    agents: useLinkIf(PERMISSIONS.agentsRead, '/agents'),
    ddos: useLinkIf(PERMISSIONS.ddosRead, '/ddos'),
    ipam: useLinkIf(PERMISSIONS.ipamRead, '/ipam'),
    storage: useLinkIf(PERMISSIONS.storageRead, '/storage'),
    backups: useLinkIf(PERMISSIONS.storageRead, '/backups'),
  }
  const loading = !o
  const ipSize = parseCount(o?.ipam.v4_size)

  return (
    <section
      aria-label={t('kpi.label')}
      className="grid grid-cols-1 gap-3 min-[22rem]:grid-cols-2 lg:grid-cols-4"
    >
      <AssetsTile fleet={fleet} to={links.monitoring} />
      <StatTile
        label={t('kpi.problems.label')}
        icon={<TriangleAlert />}
        tone={!fleet || fleet.problems === 0 ? 'neutral' : fleet.down > 0 ? 'down' : 'degraded'}
        to={links.monitoring}
        loading={loading}
        value={formatNumber(fleet?.problems)}
        hint={
          fleet && fleet.problems > 0
            ? t('kpi.problems.hint', {
                down: formatNumber(fleet.down),
                degraded: formatNumber(fleet.degraded),
              })
            : t('kpi.problems.none')
        }
      />
      <BandwidthTile
        overview={o}
        warnPct={bandwidthWarn}
        to={links.bandwidth}
        className="max-sm:col-span-full"
      />
      <StatTile
        label={t('kpi.agents.label')}
        icon={<RadioTower />}
        tone={o && o.agents.offline > 0 ? 'degraded' : 'neutral'}
        to={links.agents}
        loading={loading}
        value={
          o ? (
            <>
              {formatNumber(o.agents.online)}
              <span className="text-[0.6em] text-fg-subtle">/{formatNumber(o.agents.total)}</span>
            </>
          ) : null
        }
        hint={
          !o
            ? null
            : o.agents.total === 0
              ? t('kpi.agents.none')
              : o.agents.offline > 0
                ? t('kpi.agents.offline', { count: o.agents.offline })
                : t('kpi.agents.allOnline')
        }
      />
      {enabled('ddos') ? (
        <StatTile
          label={t('kpi.ddos.label')}
          icon={o && o.ddos.active > 0 ? <ShieldAlert /> : <ShieldCheck />}
          tone={o && o.ddos.active > 0 ? 'down' : 'neutral'}
          to={links.ddos}
          loading={loading}
          value={formatNumber(o?.ddos.active)}
          hint={o ? t('kpi.ddos.hint', { count: o.ddos.last_24h }) : null}
        />
      ) : null}
      <StatTile
        label={t('kpi.ipam.label')}
        icon={<Network />}
        tone={ipSize ? thresholdTone(o?.ipam.utilization_pct, IPAM_WARN) : 'neutral'}
        to={links.ipam}
        loading={loading}
        value={
          o && ipSize ? formatPercent(o.ipam.utilization_pct, { decimals: 0 }) : formatNumber(null)
        }
        hint={
          !o
            ? null
            : ipSize
              ? t('kpi.ipam.hint', {
                  used: formatNumber(o.ipam.v4_used),
                  size: formatNumber(ipSize),
                })
              : t('kpi.ipam.none')
        }
      />
      <StatTile
        label={t('kpi.storage.label')}
        icon={<HardDrive />}
        tone={
          o && o.storage.total_bytes > 0
            ? thresholdTone(o.storage.usage_pct, storageWarn)
            : 'neutral'
        }
        to={links.storage}
        loading={loading}
        value={
          o && o.storage.total_bytes > 0
            ? formatPercent(o.storage.usage_pct, { decimals: 0 })
            : formatNumber(null)
        }
        hint={
          !o
            ? null
            : o.storage.total_bytes > 0
              ? t('kpi.ofTotal', {
                  used: formatBytes(o.storage.used_bytes),
                  total: formatBytes(o.storage.total_bytes),
                })
              : t('kpi.storage.none')
        }
      />
      {enabled('backups') ? (
        <StatTile
          className="max-sm:col-span-full"
          label={t('kpi.backup.label')}
          icon={<DatabaseBackup />}
          tone={
            o && o.backup.failed_jobs > 0
              ? 'down'
              : o && o.backup.total_bytes > 0
                ? thresholdTone(o.backup.usage_pct, storageWarn)
                : 'neutral'
          }
          to={links.backups}
          loading={loading}
          value={
            o && o.backup.total_bytes > 0
              ? formatPercent(o.backup.usage_pct, { decimals: 0 })
              : formatNumber(null)
          }
          hint={
            !o
              ? null
              : o.backup.failed_jobs > 0
                ? t('kpi.backup.failed', { count: o.backup.failed_jobs })
                : o.backup.total_bytes > 0
                  ? t('kpi.ofTotal', {
                      used: formatBytes(o.backup.used_bytes),
                      total: formatBytes(o.backup.total_bytes),
                    })
                  : t('kpi.backup.none')
          }
        />
      ) : null}
    </section>
  )
}
