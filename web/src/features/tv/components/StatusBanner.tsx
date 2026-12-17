import {
  CircleCheck,
  CircleDashed,
  CircleHelp,
  CircleOff,
  OctagonAlert,
  TriangleAlert,
  Wrench,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { OverviewProblem } from '@/api/types'
import { Skeleton } from '@/components/ui/Skeleton'
import type { FleetSummary } from '@/features/dashboard/lib/fleet'
import { cn } from '@/lib/cn'
import { formatNumber } from '@/lib/format'

const NAMES_SHOWN = 3

const STYLES = {
  operational: {
    box: 'border-up/30 bg-[linear-gradient(100deg,var(--c-up-soft),transparent_70%)]',
    icon: 'text-up',
    title: 'text-up',
    Icon: CircleCheck,
  },
  degraded: {
    box: 'border-degraded/40 bg-[linear-gradient(100deg,var(--c-degraded-soft),transparent_75%)]',
    icon: 'text-degraded',
    title: 'text-degraded',
    Icon: TriangleAlert,
  },
  down: {
    box: 'border-down/50 bg-[linear-gradient(100deg,var(--c-down-soft),transparent_80%)]',
    icon: 'text-down',
    title: 'text-down',
    Icon: OctagonAlert,
  },
  unknown: {
    box: 'border-unknown/40 bg-[linear-gradient(100deg,var(--c-unknown-soft),transparent_75%)]',
    icon: 'text-unknown',
    title: 'text-unknown',
    Icon: CircleHelp,
  },
  maintenance: {
    box: 'border-maintenance/40 bg-[linear-gradient(100deg,var(--c-maintenance-soft),transparent_75%)]',
    icon: 'text-maintenance',
    title: 'text-maintenance',
    Icon: Wrench,
  },
  monitoring_off: {
    box: 'border-line bg-surface-2/60',
    icon: 'text-fg-muted',
    title: 'text-fg-muted',
    Icon: CircleOff,
  },
  empty: {
    box: 'border-line bg-surface-1/70',
    icon: 'text-fg-subtle',
    title: 'text-fg-muted',
    Icon: CircleDashed,
  },
} as const

/**
 * The verdict, readable from the back of the room: calm green only when every
 * asset is up, red with a slow breathing glow while something is down, amber
 * when only degraded, slate (or violet) when nothing is down or degraded but
 * some assets are unknown (or in maintenance).
 */
export function StatusBanner({
  fleet,
  problems,
}: {
  fleet: FleetSummary | null
  problems: readonly OverviewProblem[]
}) {
  const { t } = useTranslation('tv')
  if (!fleet) return <Skeleton className="h-[6.5rem] w-full rounded-[1.1rem]" />
  // Partial health: nothing down or degraded, so the worst part is unknown or maintenance.
  const partial = fleet.health === 'partial' ? (fleet.notUp[0] ?? null) : null
  const style = STYLES[fleet.health === 'partial' ? (partial?.status ?? 'unknown') : fleet.health]
  const down = problems.filter((p) => p.status === 'down')
  const named = (down.length > 0 ? down : problems).slice(0, NAMES_SHOWN).map((p) => p.name)
  const others = (down.length > 0 ? down.length : problems.length) - named.length
  const count = (n: number) => ({ count: n, formatted: formatNumber(n) })

  const title = partial
    ? t(`banner.${partial.status}`, count(partial.count))
    : fleet.health === 'operational'
      ? t('banner.operational')
      : fleet.health === 'down'
        ? t('banner.down', count(fleet.down))
        : fleet.health === 'degraded'
          ? t('banner.degraded', count(fleet.degraded))
          : t('banner.empty')
  // Shown next to the title: degraded behind an outage, maintenance behind unknown.
  const also =
    fleet.health === 'down' && fleet.degraded > 0
      ? t('banner.alsoDegraded', count(fleet.degraded))
      : partial && partial.status === 'unknown' && fleet.maintenance > 0
        ? t('banner.alsoMaintenance', count(fleet.maintenance))
        : null
  const detail =
    fleet.health === 'operational'
      ? t('banner.allUp', count(fleet.up))
      : fleet.health === 'empty'
        ? t('banner.emptyHint')
        : partial
          ? t('banner.upOf', { up: formatNumber(fleet.up), ...count(fleet.total) })
          : others > 0
            ? t('banner.namesMore', { names: named.join(', '), count: others })
            : named.join(', ')

  return (
    <div
      role="status"
      className={cn(
        'relative isolate flex min-h-[6.5rem] items-center gap-[1.5rem] overflow-hidden rounded-[1.1rem] border px-[1.8rem] py-[1.1rem]',
        style.box,
      )}
    >
      {fleet.health === 'down' ? (
        <span
          aria-hidden
          className="absolute inset-0 -z-10 animate-[blink_3.2s_ease-in-out_infinite] bg-[radial-gradient(60%_140%_at_0%_50%,var(--c-down-soft),transparent)] motion-reduce:animate-none"
        />
      ) : null}
      <style.Icon
        aria-hidden
        className={cn('size-[3.2rem] shrink-0', style.icon)}
        strokeWidth={1.75}
      />
      <div className="flex min-w-0 flex-1 flex-wrap items-baseline gap-x-[1.6rem] gap-y-[0.3rem]">
        <p
          className={cn(
            'text-[2.7rem] leading-none font-display tracking-[0.04em] uppercase',
            style.title,
          )}
        >
          {title}
        </p>
        {also ? (
          <p
            className={cn(
              'text-[1.5rem] font-semibold',
              partial ? 'text-maintenance' : 'text-degraded',
            )}
          >
            {also}
          </p>
        ) : null}
        <p className="min-w-0 truncate text-[1.35rem] text-fg-muted">{detail}</p>
      </div>
    </div>
  )
}
