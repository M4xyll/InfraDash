import type { ReactNode } from 'react'

import { StatusDot } from '@/components/data/StatusDot'
import { Skeleton } from '@/components/ui/Skeleton'
import { cn } from '@/lib/cn'
import { formatNumber, formatPercent } from '@/lib/format'
import { TONE_CLASSES, type StatusTone } from '@/lib/status'

/** One status of the breakdown. */
export interface BreakdownItem {
  key: string
  label: string
  count: number
  tone: StatusTone
  /** Makes the legend entry a toggle (e.g. filter the table). */
  onSelect?: () => void
  selected?: boolean
}

export interface StatusBreakdownCardProps {
  title: string
  icon: ReactNode
  total: number | undefined
  items: readonly BreakdownItem[]
  loading?: boolean
  /** Extra element at the right of the title (link). */
  aside?: ReactNode
}

/**
 * Count by status as a proportional bar plus a legend. The bar is
 * decorative; the legend carries the numbers for screen readers.
 */
export function StatusBreakdownCard({
  title,
  icon,
  total,
  items,
  loading,
  aside,
}: StatusBreakdownCardProps) {
  const sum = items.reduce((s, i) => s + i.count, 0)
  return (
    <section className="flex min-w-0 flex-col gap-3 panel px-4 py-3.5" aria-label={title}>
      <div className="flex items-start justify-between gap-2">
        <span className="flex items-center gap-2 text-xs font-medium text-fg-subtle">
          <span className="flex text-fg-faint [&_svg]:size-4">{icon}</span>
          {title}
        </span>
        {aside}
      </div>
      {loading ? (
        <>
          <Skeleton className="h-7 w-16" />
          <Skeleton className="h-1.5 w-full rounded-full" />
          <Skeleton className="h-4 w-3/4" />
        </>
      ) : (
        <>
          <span className="numeric text-[1.75rem] leading-none font-display text-fg">
            {formatNumber(total ?? sum)}
          </span>
          <div
            aria-hidden
            className="flex h-1.5 w-full gap-px overflow-hidden rounded-full bg-surface-3"
          >
            {items
              .filter((i) => i.count > 0)
              .map((i) => (
                <span
                  key={i.key}
                  className={cn(
                    'h-full min-w-1 transition-[flex-grow] duration-500 motion-reduce:transition-none',
                    TONE_CLASSES[i.tone].solid,
                  )}
                  style={{ flexGrow: i.count }}
                  title={`${i.label}: ${formatPercent(sum ? (i.count / sum) * 100 : 0, { decimals: 0 })}`}
                />
              ))}
          </div>
          <ul className="flex flex-wrap gap-x-3 gap-y-1.5 text-xs">
            {items.map((i) => (
              <li key={i.key}>
                <LegendEntry item={i} />
              </li>
            ))}
          </ul>
        </>
      )}
    </section>
  )
}

function LegendEntry({ item }: { item: BreakdownItem }) {
  const content = (
    <>
      <StatusDot tone={item.tone} size="sm" pulse={item.tone === 'down' && item.count > 0} />
      <span className="text-fg-muted">{item.label}</span>
      <span className={cn('numeric font-medium', item.count > 0 ? 'text-fg' : 'text-fg-faint')}>
        {formatNumber(item.count)}
      </span>
    </>
  )
  if (!item.onSelect) return <span className="inline-flex items-center gap-1.5">{content}</span>
  return (
    <button
      type="button"
      aria-pressed={item.selected ?? false}
      onClick={item.onSelect}
      className={cn(
        '-mx-1 inline-flex items-center gap-1.5 rounded-sm px-1 transition-colors hover:bg-surface-2',
        item.selected && 'bg-accent-soft ring-1 ring-accent-line',
      )}
    >
      {content}
    </button>
  )
}
