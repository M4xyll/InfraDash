import { useTranslation } from 'react-i18next'

import type { BackupTarget } from '@/api/types'
import { cn } from '@/lib/cn'
import { formatBytes, formatPercent } from '@/lib/format'
import { TONE_CLASSES } from '@/lib/status'

import { targetCapacity } from '../lib/targetCapacity'

export interface TargetCapacityBarProps {
  target: Pick<
    BackupTarget,
    'total_bytes' | 'used_bytes' | 'warn_threshold_pct' | 'capacity_source'
  >
  className?: string
}

/**
 * Capacity of one target: fill coloured against the target's own threshold,
 * with a tick at the threshold so the remaining headroom reads at a glance.
 */
export function TargetCapacityBar({ target, className }: TargetCapacityBarProps) {
  const { t } = useTranslation('backups')
  const cap = targetCapacity(target)
  const threshold = formatPercent(cap.warnPct, { decimals: 0 })

  if (!cap.known) {
    return (
      <div className={cn('flex flex-col gap-1.5', className)}>
        <div aria-hidden className="h-2 rounded-full bg-surface-3" />
        <p className="text-xs text-fg-subtle">
          {target.capacity_source === 'agent'
            ? t('targets.capacity.waitingAgent')
            : t('targets.capacity.unknown')}
        </p>
      </div>
    )
  }

  return (
    <div className={cn('flex flex-col gap-1.5', className)}>
      <div className="flex items-baseline justify-between gap-3 text-xs">
        <span className="truncate numeric text-fg-subtle">
          {t('targets.capacity.usedOf', {
            used: formatBytes(target.used_bytes),
            total: formatBytes(target.total_bytes),
          })}
        </span>
        <span className={cn('shrink-0 numeric font-medium', TONE_CLASSES[cap.tone].text)}>
          {formatPercent(cap.usedPct, { decimals: 0 })}
        </span>
      </div>
      <div
        role="meter"
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={Math.round(cap.fillPct)}
        aria-valuetext={t('targets.capacity.meterText', {
          value: formatPercent(cap.usedPct, { decimals: 0 }),
          threshold,
        })}
        aria-label={t('targets.capacity.label')}
        className="relative h-2 w-full rounded-full bg-surface-3"
      >
        <div
          className={cn(
            'h-full rounded-full transition-[width] duration-500 ease-out motion-reduce:transition-none',
            TONE_CLASSES[cap.tone].solid,
          )}
          style={{ width: `${cap.fillPct}%` }}
        />
        {/* Threshold tick: taller than the bar so it stays visible over the fill. */}
        <span
          aria-hidden
          className="absolute -top-1 -bottom-1 w-0.5 -translate-x-1/2 rounded-full bg-fg-muted ring-2 ring-surface-1"
          style={{ left: `${cap.warnPct}%` }}
        />
      </div>
      <div className="flex items-center justify-between gap-3 text-2xs text-fg-subtle">
        <span className="numeric">
          {t('targets.capacity.free', { value: formatBytes(cap.freeBytes) })}
        </span>
        <span className="inline-flex items-center gap-1 numeric">
          <span aria-hidden className="h-2.5 w-0.5 rounded-full bg-fg-muted" />
          {t('targets.capacity.threshold', { value: threshold })}
        </span>
      </div>
    </div>
  )
}
