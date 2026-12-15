import type { ReactNode } from 'react'

import { cn } from '@/lib/cn'

export interface LegendItem {
  key: string
  label: ReactNode
  color: string
  /** Value shown after the label (latest, average...). */
  value?: ReactNode
  dashed?: boolean
}

/** Series legend: line key + label (+ optional value). Text keeps text colours. */
export function ChartLegend({
  items,
  className,
}: {
  items: readonly LegendItem[]
  className?: string
}) {
  return (
    <ul className={cn('flex flex-wrap items-center gap-x-4 gap-y-1 text-xs', className)}>
      {items.map((item) => (
        <li key={item.key} className="flex items-center gap-1.5 text-fg-muted">
          <span
            aria-hidden
            className={cn(
              'h-0.5 w-3 rounded-full',
              item.dashed && 'border-t-[1.5px] border-dashed bg-transparent!',
            )}
            style={item.dashed ? { borderColor: item.color } : { backgroundColor: item.color }}
          />
          {item.label}
          {item.value !== undefined ? (
            <span className="numeric font-medium text-fg">{item.value}</span>
          ) : null}
        </li>
      ))}
    </ul>
  )
}
