import { TriangleAlert } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import type { StoragePool } from '@/api/types'
import { Bytes } from '@/components/data/Units'
import { cn } from '@/lib/cn'
import { formatBytes, formatPercent } from '@/lib/format'
import { TONE_CLASSES, usageTone } from '@/lib/status'

import { capacityLayout } from '../lib/capacity'

/**
 * The pool's capacity on one scale: physical total (track), allocated
 * (hatched) and used (solid). When allocations exceed the total, the scale
 * grows and the total becomes a marker so the overcommit is visible as length.
 */
export function PoolCapacity({ pool }: { pool: StoragePool }) {
  const { t } = useTranslation('storage')
  const layout = capacityLayout({
    total: pool.total_bytes,
    used: pool.used_bytes,
    allocated: pool.allocated_bytes,
  })
  const tone = usageTone(layout.usedOfTotal)

  return (
    <section aria-labelledby="pool-capacity-title" className="panel p-5">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h2 id="pool-capacity-title" className="text-md font-semibold text-fg">
          {t('pool.capacity')}
        </h2>
        <span className="text-sm text-fg-subtle">
          <span className={cn('numeric text-2xl font-display', TONE_CLASSES[tone].text)}>
            {formatPercent(layout.usedOfTotal, { decimals: 1 })}
          </span>{' '}
          {t('pool.usedLabel')}
        </span>
      </div>

      <div className="relative mt-6 mb-7">
        <div
          role="img"
          aria-label={t('pool.capacityAria', {
            used: formatBytes(pool.used_bytes),
            allocated: formatBytes(pool.allocated_bytes),
            total: formatBytes(pool.total_bytes),
          })}
          className="relative h-5 w-full overflow-hidden rounded-md bg-surface-inset ring-1 ring-line ring-inset"
        >
          <div
            className="absolute inset-y-0 left-0 bg-surface-3"
            style={{ width: `${layout.totalPct}%` }}
          />
          <div
            className={cn(
              'absolute inset-y-0 left-0 bg-[repeating-linear-gradient(135deg,var(--c-line-strong)_0_2px,transparent_2px_6px)]',
              layout.overcommitted &&
                'bg-[repeating-linear-gradient(135deg,var(--c-degraded-solid)_0_2px,transparent_2px_6px)] opacity-80',
            )}
            style={{ width: `${layout.allocatedPct}%` }}
          />
          <div
            className={cn(
              'absolute inset-y-0 left-0 rounded-r-sm transition-[width] duration-700 ease-out motion-reduce:transition-none',
              TONE_CLASSES[tone].solid,
            )}
            style={{ width: `${layout.usedPct}%` }}
          />
        </div>
        {layout.overcommitted ? (
          <div
            aria-hidden
            className="absolute -top-2 -bottom-2 w-0.5 -translate-x-1/2 rounded-full bg-fg"
            style={{ left: `${layout.totalPct}%` }}
          >
            <span className="absolute top-full left-1/2 mt-1 -translate-x-1/2 text-2xs font-medium whitespace-nowrap text-fg">
              {t('pool.totalMarker')}
            </span>
          </div>
        ) : null}
      </div>

      <dl className="grid grid-cols-2 gap-x-6 gap-y-4 sm:grid-cols-4">
        <Figure
          swatch={TONE_CLASSES[tone].solid}
          label={t('pool.used')}
          value={<Bytes value={pool.used_bytes} />}
        />
        <Figure
          swatch="bg-[repeating-linear-gradient(135deg,var(--c-line-strong)_0_1.5px,transparent_1.5px_3px)] ring-1 ring-line"
          label={t('pool.allocated')}
          value={<Bytes value={pool.allocated_bytes} />}
          hint={
            layout.allocatedOfTotal === null
              ? undefined
              : t('pool.ofTotal', { pct: formatPercent(layout.allocatedOfTotal, { decimals: 0 }) })
          }
        />
        <Figure
          swatch="bg-surface-inset ring-1 ring-line"
          label={t('pool.free')}
          value={<Bytes value={layout.freeBytes} />}
        />
        <Figure
          swatch="bg-surface-3 ring-1 ring-line"
          label={t('pool.total')}
          value={<Bytes value={pool.total_bytes} />}
        />
      </dl>

      {layout.overcommitted ? (
        <p className="mt-5 flex items-start gap-2 rounded-md border border-degraded/40 bg-degraded-soft px-3 py-2 text-sm text-fg">
          <TriangleAlert aria-hidden className="mt-0.5 size-4 shrink-0 text-degraded" />
          {t('pool.overcommitted', {
            amount: formatBytes(layout.overcommitBytes),
            pct: formatPercent(layout.allocatedOfTotal, { decimals: 0 }),
          })}
        </p>
      ) : null}
    </section>
  )
}

function Figure({
  swatch,
  label,
  value,
  hint,
}: {
  swatch: string
  label: string
  value: ReactNode
  hint?: string
}) {
  return (
    <div className="flex flex-col gap-0.5">
      <dt className="flex items-center gap-1.5 text-xs text-fg-subtle">
        <span aria-hidden className={cn('size-2.5 rounded-[3px]', swatch)} />
        {label}
      </dt>
      <dd className="text-xl font-display text-fg">{value}</dd>
      {hint ? <dd className="text-xs text-fg-subtle">{hint}</dd> : null}
    </div>
  )
}
