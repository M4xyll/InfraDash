import { createElement, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { StorageSummary } from '@/api/types'
import { Bytes } from '@/components/data/Units'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { Skeleton } from '@/components/ui/Skeleton'
import { cn } from '@/lib/cn'
import { formatBytes, formatPercent } from '@/lib/format'
import { TONE_CLASSES, usageTone } from '@/lib/status'

import { typeBreakdown } from '../lib/capacity'
import { POOL_TYPE_ICONS } from '../lib/poolTypes'

export interface TypeBreakdownProps {
  byType: StorageSummary['by_type'] | undefined
  loading: boolean
  className?: string
}

/**
 * Capacity by pool type as horizontal bars: bar length = the type's
 * capacity (relative to the largest), fill = its used share. Bars beat a pie
 * here: types are compared by length, and used vs capacity reads at once.
 */
export function TypeBreakdown({ byType, loading, className }: TypeBreakdownProps) {
  const { t } = useTranslation('storage')
  const rows = useMemo(() => (byType ? typeBreakdown(byType) : []), [byType])

  return (
    <Card className={className}>
      <CardHeader
        title={t('byType.title')}
        description={t('byType.description')}
        actions={
          <span className="flex items-center gap-3 text-2xs text-fg-subtle" aria-hidden>
            <span className="flex items-center gap-1">
              <span className="size-2 rounded-[2px] bg-accent" />
              {t('byType.used')}
            </span>
            <span className="flex items-center gap-1">
              <span className="size-2 rounded-[2px] bg-surface-3 ring-1 ring-line ring-inset" />
              {t('byType.capacity')}
            </span>
          </span>
        }
      />
      <CardBody>
        {loading && !byType ? (
          <div className="flex flex-col gap-4" aria-hidden>
            {[70, 45, 25].map((w) => (
              <Skeleton key={w} className="h-6" style={{ width: `${w}%` }} />
            ))}
          </div>
        ) : rows.length === 0 ? (
          <p className="py-6 text-center text-sm text-fg-subtle">{t('byType.empty')}</p>
        ) : (
          <ul className="flex flex-col gap-3.5">
            {rows.map((row) => {
              const tone = usageTone(row.usedPct)
              return (
                <li
                  key={row.type}
                  className="grid grid-cols-[minmax(0,9rem)_minmax(0,1fr)] items-center gap-x-4 gap-y-1 sm:grid-cols-[10rem_minmax(0,1fr)_8.5rem]"
                >
                  <span className="flex min-w-0 items-center gap-2 text-sm text-fg">
                    {createElement(POOL_TYPE_ICONS[row.type], {
                      'aria-hidden': true,
                      className: 'size-4 shrink-0 text-fg-subtle',
                    })}
                    <span className="truncate">{t(`types.${row.type}`)}</span>
                    <span className="numeric text-2xs text-fg-subtle">{row.pools}</span>
                  </span>
                  <div
                    role="meter"
                    aria-valuemin={0}
                    aria-valuemax={100}
                    aria-valuenow={Math.round(row.usedPct)}
                    aria-label={t('byType.aria', {
                      type: t(`types.${row.type}`),
                      used: formatBytes(row.used),
                      total: formatBytes(row.total),
                    })}
                    className="h-2.5 w-full"
                  >
                    <div
                      className="h-full overflow-hidden rounded-full bg-surface-3 ring-1 ring-line transition-[width] duration-500 ease-out ring-inset motion-reduce:transition-none"
                      style={{ width: `${Math.max(row.barPct, 2)}%` }}
                    >
                      <div
                        className={cn('h-full rounded-full', TONE_CLASSES[tone].solid)}
                        style={{ width: `${row.usedPct}%` }}
                      />
                    </div>
                  </div>
                  <span className="col-start-2 text-right text-xs text-fg-subtle sm:col-start-auto">
                    <Bytes value={row.used} className="text-fg" /> / <Bytes value={row.total} />
                    <span className="ml-1.5 numeric text-fg-faint" title={t('byType.share')}>
                      {formatPercent(row.sharePct, { decimals: 0 })}
                    </span>
                  </span>
                </li>
              )
            })}
          </ul>
        )}
      </CardBody>
    </Card>
  )
}
