import { CalendarDays, Clock, Crosshair, ShieldAlert, ShieldCheck, Zap } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { DDoSSummary } from '@/api/types'
import { StatTile } from '@/components/data/StatTile'
import { Bitrate } from '@/components/data/Units'
import { formatNumber } from '@/lib/format'

/** Six headline numbers of the anti-DDoS posture. */
export function DdosKpis({
  summary,
  loading,
}: {
  summary: DDoSSummary | undefined
  loading: boolean
}) {
  const { t } = useTranslation('ddos')
  const active = summary?.active_attacks ?? 0
  const underAttack = summary?.ips_under_attack ?? 0
  return (
    <div className="grid grid-cols-2 gap-4 md:grid-cols-3 2xl:grid-cols-6">
      <StatTile
        label={t('kpi.active')}
        value={formatNumber(summary?.active_attacks)}
        hint={active > 0 ? t('kpi.activeHint') : t('kpi.activeNone')}
        icon={<ShieldAlert />}
        tone={active > 0 ? 'down' : 'neutral'}
        loading={loading}
      />
      <StatTile
        label={t('kpi.last24h')}
        value={formatNumber(summary?.attacks_24h)}
        hint={t('kpi.attacks')}
        icon={<Clock />}
        loading={loading}
      />
      <StatTile
        label={t('kpi.last30d')}
        value={formatNumber(summary?.attacks_30d)}
        hint={t('kpi.attacks')}
        icon={<CalendarDays />}
        loading={loading}
      />
      <StatTile
        label={t('kpi.protected')}
        value={formatNumber(summary?.protected_ips)}
        hint={t('kpi.protectedHint')}
        icon={<ShieldCheck />}
        loading={loading}
      />
      <StatTile
        label={t('kpi.underAttack')}
        value={formatNumber(summary?.ips_under_attack)}
        hint={underAttack > 0 ? t('kpi.underAttackHint') : t('kpi.underAttackNone')}
        icon={<Crosshair />}
        tone={underAttack > 0 ? 'down' : 'neutral'}
        loading={loading}
      />
      <StatTile
        label={t('kpi.maxPeak')}
        value={<Bitrate bps={summary?.max_peak_bps_30d} />}
        hint={t('kpi.maxPeakHint')}
        icon={<Zap />}
        loading={loading}
      />
    </div>
  )
}
