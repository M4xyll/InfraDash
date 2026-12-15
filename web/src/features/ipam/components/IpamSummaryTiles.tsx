import { Globe, Layers, Network, PieChart, Waypoints } from 'lucide-react'
import { Trans, useTranslation } from 'react-i18next'

import type { IpamSummary } from '@/api/types'
import { StatTile } from '@/components/data/StatTile'
import { Num, Percent } from '@/components/data/Units'
import { ErrorState } from '@/components/ui/ErrorState'
import { usageTone } from '@/lib/status'

import type { V4Capacity } from '../lib/v4Capacity'
import { BigCount } from './BigCount'

export interface IpamSummaryTilesProps {
  summary: IpamSummary | undefined
  /** Usable IPv4 capacity (useV4Capacity), null when it cannot be counted. */
  capacity: V4Capacity | null
  capacityPending: boolean
  loading: boolean
  error: unknown
  onRetry: () => void
}

/**
 * Headline numbers of the IPAM overview. IPv4 "in use" and "free of" are
 * counted against the usable size, exactly like the dashboard and the TV view.
 */
export function IpamSummaryTiles({
  summary,
  capacity,
  capacityPending,
  loading,
  error,
  onRetry,
}: IpamSummaryTilesProps) {
  const { t } = useTranslation('ipam')
  if (error && !summary) {
    return (
      <div className="panel">
        <ErrorState error={error} onRetry={onRetry} size="compact" />
      </div>
    )
  }
  const v4 = summary?.v4
  const v6 = summary?.v6
  const tone = v4 && v4.utilization_pct >= 80 ? usageTone(v4.utilization_pct) : 'neutral'
  return (
    <section
      aria-label={t('summary.label')}
      className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-5"
    >
      <StatTile
        label={t('summary.v4Used')}
        icon={<Network />}
        loading={loading || capacityPending}
        value={<BigCount value={capacity?.used} />}
        hint={
          capacity ? (
            <Trans
              t={t}
              i18nKey="summary.v4UsedHint"
              components={{
                free: <BigCount value={capacity.free} />,
                size: <BigCount value={capacity.usable} />,
              }}
            />
          ) : v4 ? (
            <Trans
              t={t}
              i18nKey="usage.freeCount"
              components={{ n: <BigCount value={v4.free} /> }}
            />
          ) : null
        }
      />
      <StatTile
        label={t('summary.utilization')}
        icon={<PieChart />}
        tone={tone}
        loading={loading}
        value={<Percent value={v4?.utilization_pct} />}
        hint={
          v4
            ? t('summary.utilizationHint', {
                assigned: v4.assigned,
                reserved: v4.reserved,
              })
            : null
        }
      />
      <StatTile
        label={t('summary.v6Assigned')}
        icon={<Waypoints />}
        loading={loading}
        value={<Num value={v6?.assigned} />}
        hint={v6 ? t('summary.v6Hint', { count: v6.reserved + v6.dhcp }) : null}
      />
      <StatTile
        label={t('summary.subnets')}
        icon={<Layers />}
        loading={loading}
        value={<Num value={summary?.subnets} />}
        hint={summary ? t('summary.addresses', { count: summary.addresses }) : null}
      />
      <StatTile
        label={t('summary.publicV4')}
        icon={<Globe />}
        loading={loading}
        value={<Num value={summary?.public_v4_assigned} />}
        hint={t('summary.publicHint')}
        className="col-span-2 md:col-span-1"
      />
    </section>
  )
}
