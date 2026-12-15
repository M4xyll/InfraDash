import { ArrowDownRight, ArrowUpRight } from 'lucide-react'
import type { ReactNode } from 'react'
import { Link } from 'react-router'

import { Skeleton } from '@/components/ui/Skeleton'
import { cn } from '@/lib/cn'
import { formatPercent } from '@/lib/format'
import { TONE_CLASSES, type StatusTone } from '@/lib/status'

export interface StatTileDelta {
  /** Signed change, in percent. */
  value: number
  /** Whether an increase is good (green) or bad (rose). Default true. */
  upIsGood?: boolean
  /** Comparison period, e.g. "vs last 24 h". */
  label?: ReactNode
}

export interface StatTileProps {
  label: ReactNode
  value: ReactNode
  /** Secondary line under the value. */
  hint?: ReactNode
  icon?: ReactNode
  /** Colours the edge marker and icon: use a status tone when the number IS a status. */
  tone?: StatusTone
  delta?: StatTileDelta
  /** Sparkline / mini chart slot. */
  sparkline?: ReactNode
  /** Makes the whole tile a link. */
  to?: string
  loading?: boolean
  className?: string
}

/** Headline metric: label, big value, optional delta and trend. */
export function StatTile({
  label,
  value,
  hint,
  icon,
  tone = 'neutral',
  delta,
  sparkline,
  to,
  loading,
  className,
}: StatTileProps) {
  const t = TONE_CLASSES[tone]
  const content = (
    <>
      {tone !== 'neutral' ? (
        <span
          aria-hidden
          className={cn('absolute top-3 bottom-3 left-0 w-0.5 rounded-r-full', t.solid)}
        />
      ) : null}
      <div className="flex items-start justify-between gap-2">
        <span className="text-xs font-medium text-fg-subtle">{label}</span>
        {icon ? (
          <span
            className={cn('flex [&_svg]:size-4', tone === 'neutral' ? 'text-fg-faint' : t.text)}
          >
            {icon}
          </span>
        ) : null}
      </div>
      {loading ? (
        <Skeleton className="mt-2 h-7 w-24" />
      ) : (
        <div className="mt-1.5 flex flex-wrap items-baseline gap-x-2 gap-y-1">
          <span className="numeric text-[1.75rem] leading-none font-display text-fg">{value}</span>
          {delta ? <Delta {...delta} /> : null}
        </div>
      )}
      {hint ? <div className="mt-1.5 truncate text-xs text-fg-subtle">{hint}</div> : null}
      {sparkline ? (
        <div className={cn('mt-3 -mb-1', tone === 'neutral' ? 'text-accent' : t.text)}>
          {sparkline}
        </div>
      ) : null}
    </>
  )
  const classes = cn('relative flex min-w-0 flex-col overflow-hidden panel px-4 py-3.5', className)
  if (to) {
    return (
      <Link
        to={to}
        className={cn(
          classes,
          'transition-[border-color,box-shadow] duration-150 hover:border-line-strong hover:shadow-md',
        )}
      >
        {content}
      </Link>
    )
  }
  return <div className={classes}>{content}</div>
}

function Delta({ value, upIsGood = true, label }: StatTileDelta) {
  const up = value >= 0
  const good = up === upIsGood
  const Icon = up ? ArrowUpRight : ArrowDownRight
  return (
    <span
      className={cn(
        'inline-flex items-center gap-0.5 text-xs font-medium whitespace-nowrap',
        good ? 'text-up' : 'text-down',
      )}
    >
      <Icon className="size-3.5" aria-hidden />
      <span className="numeric">{formatPercent(Math.abs(value), { decimals: 1 })}</span>
      {label ? <span className="ml-1 font-normal text-fg-subtle">{label}</span> : null}
    </span>
  )
}
