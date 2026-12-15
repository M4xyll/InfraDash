import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'
import { formatBytes, formatPercent } from '@/lib/format'
import { TONE_CLASSES, usageTone } from '@/lib/status'

export interface UsageBarProps {
  used: number | null | undefined
  total: number | null | undefined
  /** Allocated/committed amount (may exceed total: overcommit). */
  allocated?: number | null
  /** Value formatter (default: IEC bytes). */
  format?: (value: number | null | undefined) => string
  /** Warning / critical thresholds in percent. */
  warnAt?: number
  critAt?: number
  /** Show the "used / total" legend line (default true). */
  showLegend?: boolean
  label?: ReactNode
  size?: 'sm' | 'md'
  className?: string
}

/**
 * Capacity bar: used fill coloured by threshold, allocated drawn as a hatched
 * band, and an explicit overcommit marker when allocations exceed the total.
 */
export function UsageBar({
  used,
  total,
  allocated,
  format = formatBytes,
  warnAt = 80,
  critAt = 95,
  showLegend = true,
  label,
  size = 'md',
  className,
}: UsageBarProps) {
  const { t } = useTranslation()
  const hasTotal = typeof total === 'number' && total > 0
  const usedPct = hasTotal && typeof used === 'number' ? (used / total) * 100 : null
  const allocPct = hasTotal && typeof allocated === 'number' ? (allocated / total) * 100 : null
  const tone = usageTone(usedPct, warnAt, critAt)
  const overcommit = allocPct !== null && allocPct > 100

  return (
    <div className={cn('flex min-w-0 flex-col gap-1.5', className)}>
      {label || showLegend ? (
        <div className="flex items-baseline justify-between gap-3 text-xs">
          <span className="truncate text-fg-muted">{label}</span>
          {showLegend ? (
            <span className="shrink-0 numeric text-fg-subtle">
              <span className="font-medium text-fg">{format(used)}</span> / {format(total)}
              {usedPct !== null ? (
                <span className="ml-1.5 text-fg-muted">
                  {formatPercent(usedPct, { decimals: 0 })}
                </span>
              ) : null}
            </span>
          ) : null}
        </div>
      ) : null}
      <div
        role="meter"
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={usedPct === null ? undefined : Math.round(usedPct)}
        aria-label={typeof label === 'string' ? label : t('common:usage.used')}
        className={cn(
          'relative w-full overflow-hidden rounded-full bg-surface-3',
          size === 'sm' ? 'h-1.5' : 'h-2',
        )}
      >
        {allocPct !== null ? (
          <div
            className="absolute inset-y-0 left-0 bg-[repeating-linear-gradient(135deg,var(--c-line-strong)_0_2px,transparent_2px_5px)]"
            style={{ width: `${Math.min(100, allocPct)}%` }}
          />
        ) : null}
        <div
          className={cn(
            'relative h-full rounded-full transition-[width] duration-500 ease-out',
            TONE_CLASSES[tone].solid,
          )}
          style={{ width: `${Math.max(0, Math.min(100, usedPct ?? 0))}%` }}
        />
      </div>
      {allocPct !== null ? (
        <div className="flex items-center justify-between gap-2 text-2xs text-fg-subtle">
          <span className="inline-flex items-center gap-1">
            <span
              aria-hidden
              className="inline-block size-2 rounded-[2px] bg-[repeating-linear-gradient(135deg,var(--c-line-strong)_0_1.5px,transparent_1.5px_3px)]"
            />
            {t('common:usage.allocated')} {format(allocated)}
          </span>
          {overcommit ? (
            <span className="font-medium text-degraded">
              {t('common:usage.overcommit', { value: formatPercent(allocPct, { decimals: 0 }) })}
            </span>
          ) : null}
        </div>
      ) : null}
    </div>
  )
}
