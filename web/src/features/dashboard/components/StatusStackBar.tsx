import { useTranslation } from 'react-i18next'

import type { AssetStatus } from '@/api/types'
import { cn } from '@/lib/cn'
import { formatNumber } from '@/lib/format'
import { statusTone, TONE_CLASSES } from '@/lib/status'

import { statusSegments } from '../lib/statusSegments'

export interface StatusStackBarProps {
  counts: Partial<Record<AssetStatus, number>>
  size?: 'sm' | 'md'
  /** Accessible name prefix, e.g. "Servers". */
  label?: string
  className?: string
}

/**
 * One whole split by status, worst first, with a 2px gap between parts. The
 * accessible name lists every part, so the colours are never the only cue.
 */
export function StatusStackBar({ counts, size = 'sm', label, className }: StatusStackBarProps) {
  const { t } = useTranslation()
  const segments = statusSegments(counts)
  const description = segments
    .map((s) => `${formatNumber(s.count)} ${t(`common:status.asset.${s.status}`)}`)
    .join(', ')
  return (
    <div
      role="img"
      aria-label={
        label ? `${label}: ${description || formatNumber(0)}` : description || formatNumber(0)
      }
      className={cn(
        'flex w-full gap-[2px] overflow-hidden rounded-full bg-surface-3',
        size === 'sm' ? 'h-1.5' : 'h-2',
        className,
      )}
    >
      {segments.map((s) => (
        <span
          key={s.status}
          className={cn(
            'h-full min-w-1 rounded-[1px] transition-[flex-grow] duration-700 ease-out first:rounded-l-full last:rounded-r-full',
            TONE_CLASSES[statusTone('asset', s.status)].solid,
          )}
          style={{ flexGrow: s.count, flexBasis: 0 }}
        />
      ))}
    </div>
  )
}
