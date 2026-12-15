import { useMemo } from 'react'
import { Trans, useTranslation } from 'react-i18next'

import type { SubnetUsage } from '@/api/types'
import { cn } from '@/lib/cn'
import { formatPercent } from '@/lib/format'

import { formatCount } from '../lib/bigCount'
import { parseCidr } from '../lib/cidr'
import { SEGMENT_FILL_CLASSES } from '../lib/slotStyles'
import { freeCount, usageSegments } from '../lib/usage'
import { BigCount } from './BigCount'

export interface SubnetUsageBarProps {
  usage: SubnetUsage
  /** The subnet: the bar is drawn against its usable size, like the percentage. */
  cidr: string
  /** Show "N free" next to the bar (default true). */
  showFree?: boolean
  className?: string
}

/**
 * Segmented usage bar (assigned / reserved / DHCP / deprecated) plus the
 * free count. Segments of tiny shares keep a visible minimum width, which
 * matters for IPv6 where a few addresses are a vanishing fraction.
 */
export function SubnetUsageBar({ usage, cidr, showFree = true, className }: SubnetUsageBarProps) {
  const { t, i18n } = useTranslation('ipam')
  const segments = useMemo(() => usageSegments(usage, parseCidr(cidr)?.usable), [usage, cidr])
  const free = freeCount(usage)
  const locale = i18n.language.startsWith('fr') ? 'fr' : 'en'

  const description = [
    ...segments.map((s) => `${t(`usage.${s.key}`)} ${formatCount(s.count, locale).text}`),
    `${t('usage.free')} ${formatCount(free, locale).text}`,
  ].join(', ')

  return (
    <div className={cn('flex min-w-0 items-center gap-2.5', className)}>
      <div
        role="img"
        aria-label={t('usage.aria', {
          pct: formatPercent(usage.utilization_pct, { decimals: 1 }),
          details: description,
        })}
        className="flex h-1.5 min-w-16 flex-1 overflow-hidden rounded-full bg-surface-3"
      >
        {segments.map((s) => (
          <span
            key={s.key}
            className={cn(
              'h-full first:rounded-l-full last:rounded-r-full',
              SEGMENT_FILL_CLASSES[s.key],
            )}
            style={{ width: `${s.displayPct}%` }}
          />
        ))}
      </div>
      {showFree ? (
        <span className="w-24 shrink-0 text-right text-xs text-fg-subtle">
          <Trans
            t={t}
            i18nKey="usage.freeCount"
            components={{ n: <BigCount value={free} className="font-medium text-fg-muted" /> }}
          />
        </span>
      ) : null}
    </div>
  )
}
