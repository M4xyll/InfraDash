import { ArrowDown, ArrowUp } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import type { TopoNode } from '@/api/types'
import { Bitrate } from '@/components/data/Units'
import { cn } from '@/lib/cn'
import { formatPercent } from '@/lib/format'
import { TONE_CLASSES, usageTone } from '@/lib/status'

import { useLiveSample } from '../../hooks/useLiveSample'
import { memoryPct } from '../../lib/nodeLinks'

/** Live CPU, memory and traffic of an asset node (graph values until a sample arrives). */
export function NodeLiveStats({ node }: { node: TopoNode }) {
  const { t } = useTranslation('topology')
  const live = useLiveSample(node.ref_id)
  const cpu = live?.cpu_pct ?? node.data.cpu_pct ?? null
  const mem = memoryPct(live, node.data.mem_pct)
  const rx = live?.net_rx_bps ?? node.data.rx_bps ?? null
  const tx = live?.net_tx_bps ?? node.data.tx_bps ?? null

  return (
    <section aria-labelledby="topology-panel-live" className="flex flex-col gap-2.5">
      <h3
        id="topology-panel-live"
        className="flex items-center gap-1.5 text-xs font-medium text-fg-subtle"
      >
        {t('panel.live')}
        {live ? (
          <span aria-hidden className="size-1.5 animate-blink rounded-full bg-up-solid" />
        ) : null}
      </h3>
      <Meter label={t('metrics.cpu')} value={cpu} />
      <Meter label={t('metrics.memory')} value={mem} />
      <div className="grid grid-cols-2 gap-2">
        <Rate icon={<ArrowDown />} label={t('metrics.rx')} value={rx} />
        <Rate icon={<ArrowUp />} label={t('metrics.tx')} value={tx} />
      </div>
    </section>
  )
}

function Meter({ label, value }: { label: string; value: number | null }) {
  const tone = usageTone(value)
  return (
    <div className="flex items-center gap-2 text-xs">
      <span className="w-16 shrink-0 text-fg-muted">{label}</span>
      <div
        role="meter"
        aria-label={label}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={value === null ? undefined : Math.round(value)}
        className="h-1.5 flex-1 overflow-hidden rounded-full bg-surface-3"
      >
        <div
          className={cn(
            'h-full rounded-full transition-[width] duration-500',
            TONE_CLASSES[tone].solid,
          )}
          style={{ width: `${value === null ? 0 : Math.min(100, Math.max(0, value))}%` }}
        />
      </div>
      <span className={cn('w-10 text-right numeric', value === null ? 'text-fg-faint' : 'text-fg')}>
        {formatPercent(value, { decimals: 0 })}
      </span>
    </div>
  )
}

function Rate({ icon, label, value }: { icon: ReactNode; label: string; value: number | null }) {
  return (
    <div className="flex flex-col gap-0.5 rounded-md border border-line-subtle bg-surface-2 px-2.5 py-1.5">
      <span className="flex items-center gap-1 text-2xs text-fg-subtle [&_svg]:size-3">
        {icon}
        {label}
      </span>
      <Bitrate bps={value} className="text-sm font-medium text-fg" />
    </div>
  )
}
