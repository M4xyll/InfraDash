import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'
import { formatPercent } from '@/lib/format'
import { TONE_CLASSES, usageTone } from '@/lib/status'

/** Thin capacity bar with its percentage (storage pools, backup targets). */
export function UsageMini({ pct }: { pct: number | null | undefined }) {
  const { t } = useTranslation('topology')
  const value = typeof pct === 'number' && Number.isFinite(pct) ? pct : null
  const tone = usageTone(value)
  return (
    <div className="flex items-center gap-2 text-2xs">
      <div
        role="meter"
        aria-label={t('metrics.usage')}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={value === null ? undefined : Math.round(value)}
        className="h-1 flex-1 overflow-hidden rounded-full bg-surface-3"
      >
        <div
          className={cn('h-full rounded-full', TONE_CLASSES[tone].solid)}
          style={{ width: `${value === null ? 0 : Math.min(100, Math.max(0, value))}%` }}
        />
      </div>
      <span
        className={cn('w-8 text-right numeric', value === null ? 'text-fg-faint' : 'text-fg-muted')}
      >
        {formatPercent(value, { decimals: 0 })}
      </span>
    </div>
  )
}
