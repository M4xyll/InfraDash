import type { ReactNode } from 'react'

import { cn } from '@/lib/cn'

export interface ChartTooltipEntry {
  key: string
  label: ReactNode
  color: string
  value: number | null | undefined
}

export interface ChartTooltipCardProps {
  title: ReactNode
  entries: readonly ChartTooltipEntry[]
  format: (value: number | null | undefined) => string
  className?: string
}

/** Tooltip body shared by every chart: time, then one row per series. */
export function ChartTooltipCard({ title, entries, format, className }: ChartTooltipCardProps) {
  return (
    <div
      className={cn(
        'min-w-40 rounded-md border border-line bg-surface-3 px-2.5 py-2 text-xs shadow-md',
        className,
      )}
    >
      <div className="mb-1.5 text-fg-subtle">{title}</div>
      <ul className="flex flex-col gap-1">
        {entries.map((e) => (
          <li key={e.key} className="flex items-center justify-between gap-4">
            <span className="flex items-center gap-1.5 text-fg-muted">
              <span
                aria-hidden
                className="h-0.5 w-2.5 rounded-full"
                style={{ backgroundColor: e.color }}
              />
              {e.label}
            </span>
            <span className="numeric font-medium text-fg">{format(e.value)}</span>
          </li>
        ))}
      </ul>
    </div>
  )
}
