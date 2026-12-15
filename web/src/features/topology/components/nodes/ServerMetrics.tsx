import { ArrowDown, ArrowUp } from 'lucide-react'
import { memo, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import type { TopoNodeData } from '@/api/types'
import { cn } from '@/lib/cn'
import { EMPTY_VALUE, formatBitrate, formatPercent } from '@/lib/format'
import { TONE_CLASSES, usageTone } from '@/lib/status'

import { useLiveSample } from '../../hooks/useLiveSample'

/**
 * CPU bar and live rx/tx of a server card. Its own component so a metrics
 * tick re-renders these two rows only, never the node frame.
 */
export const ServerMetrics = memo(function ServerMetrics({
  assetId,
  fallback,
}: {
  assetId: string | null
  fallback: TopoNodeData
}) {
  const { t } = useTranslation('topology')
  const live = useLiveSample(assetId)
  const cpu = live?.cpu_pct ?? fallback.cpu_pct ?? null
  const rx = live?.net_rx_bps ?? fallback.rx_bps ?? null
  const tx = live?.net_tx_bps ?? fallback.tx_bps ?? null
  const tone = usageTone(cpu)
  const width = cpu === null ? 0 : Math.max(0, Math.min(100, cpu))

  return (
    <div className="flex flex-col gap-2 px-3">
      <div className="flex items-center gap-2 text-2xs">
        <span className="w-7 shrink-0 font-medium text-fg-subtle">{t('metrics.cpuShort')}</span>
        <div
          role="meter"
          aria-label={t('metrics.cpu')}
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={cpu === null ? undefined : Math.round(cpu)}
          className="h-1.5 flex-1 overflow-hidden rounded-full bg-surface-3"
        >
          <div
            className={cn(
              'h-full rounded-full transition-[width] duration-500 ease-out',
              TONE_CLASSES[tone].solid,
            )}
            style={{ width: `${width}%` }}
          />
        </div>
        <span
          className={cn(
            'w-9 shrink-0 text-right numeric',
            cpu === null ? 'text-fg-faint' : 'text-fg-muted',
          )}
        >
          {formatPercent(cpu, { decimals: 0 })}
        </span>
      </div>
      <div className="flex items-center gap-3 numeric text-2xs text-fg-muted">
        <Rate icon={<ArrowDown />} label={t('metrics.rx')} value={rx} />
        <Rate icon={<ArrowUp />} label={t('metrics.tx')} value={tx} />
      </div>
    </div>
  )
})

function Rate({ icon, label, value }: { icon: ReactNode; label: string; value: number | null }) {
  return (
    <span className="inline-flex min-w-0 items-center gap-1" title={label}>
      <span aria-hidden className="text-fg-faint [&_svg]:size-3">
        {icon}
      </span>
      <span className="sr-only">{label}</span>
      <span className={cn('truncate', value === null && 'text-fg-faint')}>
        {value === null ? EMPTY_VALUE : formatBitrate(value, { decimals: 1 })}
      </span>
    </span>
  )
}
