import { useTranslation } from 'react-i18next'

import { Tooltip } from '@/components/ui/Tooltip'
import { cn } from '@/lib/cn'

export interface TagListProps {
  tags: readonly string[]
  /** Tags shown before collapsing into "+N" (default 3). */
  max?: number
  /** Called when a tag is clicked (e.g. filter by tag). */
  onTagClick?: (tag: string) => void
  className?: string
}

/** Compact list of tags with overflow. */
export function TagList({ tags, max = 3, onTagClick, className }: TagListProps) {
  const { t } = useTranslation()
  if (tags.length === 0) return null
  const visible = tags.slice(0, max)
  const hidden = tags.slice(max)
  const chip =
    'inline-flex h-5 items-center rounded-xs border border-line bg-surface-2 px-1.5 font-mono text-[0.68rem] text-fg-muted'
  return (
    <ul className={cn('flex flex-wrap items-center gap-1', className)}>
      {visible.map((tag) => (
        <li key={tag}>
          {onTagClick ? (
            <button
              type="button"
              className={cn(chip, 'transition-colors hover:border-accent-line hover:text-fg')}
              onClick={(e) => {
                e.stopPropagation()
                onTagClick(tag)
              }}
            >
              {tag}
            </button>
          ) : (
            <span className={chip}>{tag}</span>
          )}
        </li>
      ))}
      {hidden.length > 0 ? (
        <li>
          <Tooltip content={hidden.join(', ')}>
            <button
              type="button"
              // The name keeps the visible "+N" (label in name) and lists the tags.
              aria-label={t('common:tags.more', { count: hidden.length, tags: hidden.join(', ') })}
              className={cn(chip, 'font-sans text-fg-subtle')}
            >
              +{hidden.length}
            </button>
          </Tooltip>
        </li>
      ) : null}
    </ul>
  )
}
