import {
  ArrowDownLeft,
  ArrowUpRight,
  ChartNoAxesColumn,
  Database,
  Gauge,
  Mountain,
} from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import type { BandwidthStats } from '@/api/types'
import { Bitrate, Bytes } from '@/components/data/Units'
import { Skeleton } from '@/components/ui/Skeleton'

interface StatCardProps {
  label: string
  hint: string
  icon: ReactNode
  rx: ReactNode
  tx: ReactNode
  loading: boolean
}

function StatCard({ label, hint, icon, rx, tx, loading }: StatCardProps) {
  const { t } = useTranslation('bandwidth')
  return (
    <div className="flex min-w-0 flex-col gap-2.5 panel px-4 py-3.5">
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <p className="text-xs font-medium text-fg-subtle">{label}</p>
          <p className="truncate text-2xs text-fg-faint">{hint}</p>
        </div>
        <span className="flex text-fg-faint [&_svg]:size-4">{icon}</span>
      </div>
      <dl className="flex flex-col gap-1.5">
        {(
          [
            ['rx', rx, ArrowDownLeft, 'var(--c-chart-1)'],
            ['tx', tx, ArrowUpRight, 'var(--c-chart-2)'],
          ] as const
        ).map(([key, value, Icon, color]) => (
          <div key={key} className="flex items-baseline justify-between gap-3">
            <dt className="flex items-center gap-1 text-xs text-fg-muted">
              <Icon className="size-3.5 self-center" style={{ color }} aria-hidden />
              {t(key === 'rx' ? 'live.inbound' : 'live.outbound')}
            </dt>
            <dd className="text-lg leading-tight font-display text-fg">
              {loading ? <Skeleton className="h-5 w-20" /> : value}
            </dd>
          </div>
        ))}
      </dl>
    </div>
  )
}

/** Average, peak, 95th percentile and volume of the selected range, per direction. */
export function StatsCards({
  stats,
  loading,
}: {
  stats: BandwidthStats | undefined
  loading: boolean
}) {
  const { t } = useTranslation('bandwidth')
  const busy = loading && !stats
  return (
    <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <StatCard
        label={t('stats.avg')}
        hint={t('stats.avgHint')}
        icon={<Gauge />}
        rx={<Bitrate bps={stats?.rx_avg} />}
        tx={<Bitrate bps={stats?.tx_avg} />}
        loading={busy}
      />
      <StatCard
        label={t('stats.max')}
        hint={t('stats.maxHint')}
        icon={<Mountain />}
        rx={<Bitrate bps={stats?.rx_max} />}
        tx={<Bitrate bps={stats?.tx_max} />}
        loading={busy}
      />
      <StatCard
        label={t('stats.p95')}
        hint={t('stats.p95Hint')}
        icon={<ChartNoAxesColumn />}
        rx={<Bitrate bps={stats?.rx_p95} />}
        tx={<Bitrate bps={stats?.tx_p95} />}
        loading={busy}
      />
      <StatCard
        label={t('stats.total')}
        hint={t('stats.totalHint')}
        icon={<Database />}
        rx={<Bytes value={stats?.rx_bytes} />}
        tx={<Bytes value={stats?.tx_bytes} />}
        loading={busy}
      />
    </div>
  )
}
