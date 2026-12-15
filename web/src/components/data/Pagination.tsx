import { ChevronLeft, ChevronRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { IconButton } from '@/components/ui/IconButton'
import { Select } from '@/components/ui/Select'
import { cn } from '@/lib/cn'
import { formatNumber } from '@/lib/format'

export interface PaginationProps {
  total: number
  limit: number
  offset: number
  onOffsetChange: (offset: number) => void
  /** Enables the page-size selector. */
  onLimitChange?: (limit: number) => void
  pageSizes?: readonly number[]
  className?: string
}

/** limit/offset pagination: "1–50 of 230", page size, previous/next. */
export function Pagination({
  total,
  limit,
  offset,
  onOffsetChange,
  onLimitChange,
  pageSizes = [25, 50, 100, 200],
  className,
}: PaginationProps) {
  const { t } = useTranslation()
  const from = total === 0 ? 0 : offset + 1
  const to = Math.min(offset + limit, total)
  const hasPrev = offset > 0
  const hasNext = offset + limit < total
  return (
    <nav
      aria-label={t('common:pagination.label')}
      className={cn(
        'flex flex-wrap items-center justify-between gap-3 text-xs text-fg-subtle',
        className,
      )}
    >
      <span className="numeric" aria-live="polite">
        {t('common:pagination.range', {
          from: formatNumber(from),
          to: formatNumber(to),
          total: formatNumber(total),
        })}
      </span>
      <div className="flex items-center gap-3">
        {onLimitChange ? (
          <div className="flex items-center gap-2">
            <span>{t('common:pagination.perPage')}</span>
            <Select
              size="sm"
              className="w-18"
              value={String(limit)}
              onValueChange={(v) => {
                onLimitChange(Number(v))
                onOffsetChange(0)
              }}
              options={pageSizes.map((s) => ({ value: String(s), label: String(s) }))}
              aria-label={t('common:pagination.perPage')}
            />
          </div>
        ) : null}
        <div className="flex items-center gap-1">
          <IconButton
            size="sm"
            variant="outline"
            label={t('common:pagination.previous')}
            icon={<ChevronLeft />}
            disabled={!hasPrev}
            onClick={() => onOffsetChange(Math.max(0, offset - limit))}
          />
          <IconButton
            size="sm"
            variant="outline"
            label={t('common:pagination.next')}
            icon={<ChevronRight />}
            disabled={!hasNext}
            onClick={() => onOffsetChange(offset + limit)}
          />
        </div>
      </div>
    </nav>
  )
}
