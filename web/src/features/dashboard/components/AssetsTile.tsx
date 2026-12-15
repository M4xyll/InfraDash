import { Server } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { StatTile } from '@/components/data/StatTile'
import { formatNumber } from '@/lib/format'

import type { FleetSummary } from '../lib/fleet'
import { StatusStackBar } from './StatusStackBar'

/** Assets up out of the total, with the whole fleet as a stacked status bar. */
export function AssetsTile({ fleet, to }: { fleet: FleetSummary | null; to?: string }) {
  const { t } = useTranslation('dashboard')
  return (
    <StatTile
      label={t('kpi.assets.label')}
      icon={<Server />}
      tone={fleet && fleet.total > 0 && fleet.up === fleet.total ? 'up' : 'neutral'}
      to={to}
      loading={!fleet}
      value={
        fleet ? (
          <>
            {formatNumber(fleet.up)}
            <span className="text-[0.6em] text-fg-subtle">/{formatNumber(fleet.total)}</span>
          </>
        ) : null
      }
      hint={
        fleet
          ? fleet.total === 0
            ? t('kpi.assets.empty')
            : t('kpi.assets.hint', { count: fleet.total, total: formatNumber(fleet.total) })
          : null
      }
      sparkline={
        <div className="flex h-6 items-center">
          {fleet ? (
            <StatusStackBar counts={fleet} label={t('kpi.assets.bar')} className="text-fg" />
          ) : null}
        </div>
      }
    />
  )
}
