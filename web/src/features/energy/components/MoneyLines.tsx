import type { Money } from '@/api/types'
import { cn } from '@/lib/cn'
import { EMPTY_VALUE } from '@/lib/format'

import { formatMoney } from '../lib/money'

/**
 * Amounts of several currencies, one per line: they are never converted or
 * added together (a location may switch currency mid-month).
 */
export function MoneyLines({
  items,
  format = (m) => formatMoney(m.amount, m.currency),
  empty = EMPTY_VALUE,
  className,
}: {
  items: readonly Money[]
  format?: (m: Money) => string
  empty?: string
  className?: string
}) {
  if (items.length === 0) return <span className={cn('text-fg-faint', className)}>{empty}</span>
  return (
    <span className={cn('inline-flex flex-col', className)}>
      {items.map((m) => (
        <span key={m.currency} className="numeric whitespace-nowrap">
          {format(m)}
        </span>
      ))}
    </span>
  )
}
