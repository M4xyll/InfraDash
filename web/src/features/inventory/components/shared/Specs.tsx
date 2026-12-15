import { Cpu, HardDrive, MemoryStick } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { Asset } from '@/api/types'
import { cn } from '@/lib/cn'
import { EMPTY_VALUE } from '@/lib/format'

import { specParts } from '../../lib/format'

/**
 * CPU cores, memory and disk of an asset: wrapping on one line (cards), or a
 * two-line grid (tables) so rows keep the height of the live usage bars.
 */
export function Specs({
  asset,
  layout = 'inline',
  className,
}: {
  asset: Pick<Asset, 'cpu_cores' | 'memory_bytes' | 'disk_bytes'>
  layout?: 'inline' | 'grid'
  className?: string
}) {
  const { t } = useTranslation('inventory')
  const parts = specParts(asset)
  if (parts.cores === null && parts.memory === null && parts.disk === null) {
    return <span className={cn('text-fg-faint', className)}>{EMPTY_VALUE}</span>
  }
  const item = 'inline-flex items-center gap-1 whitespace-nowrap'
  const icon = 'size-3.5 text-fg-faint'
  return (
    <span
      className={cn(
        'numeric text-xs text-fg-muted',
        layout === 'grid'
          ? 'grid grid-cols-[auto_auto] justify-start gap-x-3 gap-y-1'
          : 'inline-flex flex-wrap items-center gap-x-3 gap-y-0.5',
        className,
      )}
    >
      {parts.cores !== null ? (
        <span className={item}>
          <Cpu className={icon} aria-hidden />
          {t('specs.cores', { count: parts.cores })}
        </span>
      ) : null}
      {parts.memory !== null ? (
        <span className={item}>
          <MemoryStick className={icon} aria-hidden />
          <span className="sr-only">{t('specs.memory')}</span>
          {parts.memory}
        </span>
      ) : null}
      {parts.disk !== null ? (
        <span className={item}>
          <HardDrive className={icon} aria-hidden />
          <span className="sr-only">{t('specs.disk')}</span>
          {parts.disk}
        </span>
      ) : null}
    </span>
  )
}
