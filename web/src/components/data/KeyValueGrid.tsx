import { Fragment, type ReactNode } from 'react'

import { CopyButton } from '@/components/ui/CopyButton'
import { cn } from '@/lib/cn'
import { EMPTY_VALUE } from '@/lib/format'
import { splitAtSeparators } from '@/lib/text'

export interface KeyValueItem {
  label: ReactNode
  value: ReactNode
  /** Monospace value (IDs, paths, hashes). */
  mono?: boolean
  /** Adds a copy button for this raw text. */
  copy?: string
  /** Spans the full row. */
  wide?: boolean
}

export interface KeyValueGridProps {
  items: readonly KeyValueItem[]
  /** Columns at large sizes (default 2). */
  columns?: 1 | 2 | 3
  className?: string
}

/** Definition list of properties (asset detail, settings summaries). */
export function KeyValueGrid({ items, columns = 2, className }: KeyValueGridProps) {
  return (
    <dl
      className={cn(
        'grid grid-cols-1 gap-x-6 gap-y-3',
        columns === 2 && 'sm:grid-cols-2',
        columns === 3 && 'sm:grid-cols-2 lg:grid-cols-3',
        className,
      )}
    >
      {items.map((item, i) => {
        const empty = item.value === null || item.value === undefined || item.value === ''
        return (
          <div
            key={i}
            className={cn('flex min-w-0 flex-col gap-0.5', item.wide && 'sm:col-span-full')}
          >
            <dt className="text-xs text-fg-subtle">{item.label}</dt>
            <dd className="flex min-w-0 items-center gap-1 text-sm text-fg">
              <span
                className={cn(
                  'min-w-0 break-words',
                  item.mono && 'font-mono text-[0.8rem]',
                  empty && 'text-fg-faint',
                )}
              >
                {empty ? (
                  EMPTY_VALUE
                ) : item.mono && typeof item.value === 'string' ? (
                  <BreakableText text={item.value} />
                ) : (
                  item.value
                )}
              </span>
              {item.copy ? (
                <CopyButton value={item.copy} size="xs" className="[&_svg]:size-3" />
              ) : null}
            </dd>
          </div>
        )
      })}
    </dl>
  )
}

/**
 * Identifier text that wraps between its parts (after dots, slashes...)
 * before falling back to hyphens or, last, to `break-words`.
 */
function BreakableText({ text }: { text: string }) {
  return splitAtSeparators(text).map((part, i) => (
    <Fragment key={i}>
      {i > 0 ? <wbr /> : null}
      {part}
    </Fragment>
  ))
}
