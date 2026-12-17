import { Tv } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { Overview } from '@/api/types'
import { StatusDot } from '@/components/data/StatusDot'
import { Button } from '@/components/ui/Button'
import { Skeleton } from '@/components/ui/Skeleton'
import { useMe } from '@/features/auth/api'
import { formatTime } from '@/lib/format'
import { useInstanceName } from '@/lib/hooks/useInstanceName'
import { useNow } from '@/lib/hooks/useNow'
import { useFeatures } from '@/lib/hooks/useFeatures'

import { healthTone, type FleetSummary } from '../lib/fleet'
import { dayPart, greetingName } from '../lib/greeting'
import { LiveClock } from './LiveClock'

export interface DashboardHeaderProps {
  overview: Overview | undefined
  fleet: FleetSummary | null
  /** Epoch ms of the last successful overview refresh (0 before the first). */
  updatedAt: number
  /** Epoch ms of the last successful refresh when the latest one failed. */
  staleSince: number | null
  /** First load still in flight (the verdict line shows a placeholder). */
  loading: boolean
}

/** Instance name, greeting with a one-line verdict, clock and live state. */
export function DashboardHeader({
  overview,
  fleet,
  updatedAt,
  staleSince,
  loading,
}: DashboardHeaderProps) {
  const { t } = useTranslation('dashboard')
  const { data: me } = useMe()
  const fallbackName = useInstanceName()
  const minute = useNow(60_000)
  const instance = overview?.instance_name.trim() || fallbackName
  const greeting = t(`header.greeting.${dayPart(new Date(minute).getHours())}`)
  const name = greetingName(me?.user)
  const ddos = useFeatures().enabled('ddos')
  const attacks = ddos ? (overview?.ddos.active ?? 0) : 0

  return (
    <header className="flex flex-col gap-4 pb-1 sm:flex-row sm:items-end sm:justify-between">
      <div className="min-w-0">
        <p className="flex items-center gap-2 text-2xs font-semibold tracking-[0.14em] text-fg-subtle uppercase">
          <StatusDot tone={fleet ? healthTone(fleet.health) : 'unknown'} size="sm" />
          <span className="truncate">{instance}</span>
        </p>
        <h1 className="mt-1.5 truncate text-2xl font-display text-fg sm:text-3xl">
          {name ? t('header.greetingNamed', { greeting, name }) : greeting}
        </h1>
        <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-fg-subtle">
          {fleet ? <Verdict fleet={fleet} /> : loading ? <Skeleton className="h-4 w-64" /> : null}
          {attacks > 0 ? (
            <span className="font-medium text-down">{t('header.attacks', { count: attacks })}</span>
          ) : null}
          {staleSince !== null ? (
            <span role="status" className="text-degraded">
              {t('header.stale', { time: formatTime(staleSince) })}
            </span>
          ) : null}
        </div>
      </div>
      <div className="flex shrink-0 items-center gap-3">
        {/* Phones stack this row under the title: line the icon up with the text edge. */}
        <Button asChild variant="ghost" size="sm" className="max-sm:-ml-2.5">
          <Link to="/tv">
            <Tv aria-hidden />
            {t('header.openTv')}
          </Link>
        </Button>
        <LiveClock
          updatedAt={updatedAt}
          className="hidden border-l border-line-subtle pl-3 sm:flex"
        />
      </div>
    </header>
  )
}

function Verdict({ fleet }: { fleet: FleetSummary }) {
  const { t } = useTranslation('dashboard')
  switch (fleet.health) {
    case 'empty':
      return <span>{t('header.summary.empty')}</span>
    case 'operational':
      return <span>{t('header.summary.operational')}</span>
    case 'partial':
      return (
        <span className="font-medium text-fg-muted">
          {t('header.summary.partial', { count: fleet.total - fleet.up })}
        </span>
      )
    default:
      return (
        <span
          className={
            fleet.health === 'down' ? 'font-medium text-down' : 'font-medium text-degraded'
          }
        >
          {t('header.summary.attention', { count: fleet.problems })}
        </span>
      )
  }
}
