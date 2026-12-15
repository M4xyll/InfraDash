import type { NodeProps } from '@xyflow/react'
import { ArrowDown, ArrowUp, Globe } from 'lucide-react'
import { memo } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'
import { formatBitrate } from '@/lib/format'
import { useBandwidthTotal } from '@/lib/realtime'

import type { TopoFlowNode } from '../../lib/types'
import { NodeA11yLabel } from './NodeA11yLabel'
import { NodeHandles } from './NodeHandles'

/** The internet: a globe the uplinks fan out from, with live fleet traffic. */
export const InternetNode = memo(function InternetNode({
  data,
  selected,
  sourcePosition,
  targetPosition,
}: NodeProps<TopoFlowNode>) {
  const { t } = useTranslation('topology')
  const total = useBandwidthTotal()
  const rx = total?.rx_bps ?? data.topo.data.rx_bps ?? null
  const tx = total?.tx_bps ?? data.topo.data.tx_bps ?? null

  return (
    <div className="topo-node flex size-full flex-col items-center gap-2 rounded-xl pt-1">
      <NodeHandles source={sourcePosition} target={targetPosition} />
      <div
        className={cn(
          'relative grid size-16 place-items-center rounded-full border bg-surface-1 text-accent-ink shadow-md',
          selected ? 'border-accent ring-2 ring-accent/30' : 'border-accent-line',
        )}
      >
        <span
          aria-hidden
          className="absolute -inset-2 rounded-full border border-dashed border-accent-line opacity-70"
        />
        <span aria-hidden className="absolute inset-1.5 rounded-full bg-accent-soft" />
        <Globe aria-hidden className="relative size-7" strokeWidth={1.5} />
      </div>
      <div className="flex flex-col items-center leading-tight">
        <span className="text-sm font-display text-fg">{t('nodeType.internet')}</span>
        <NodeA11yLabel type="internet" status={null} />
        {rx !== null || tx !== null ? (
          <span className="mt-0.5 inline-flex items-center gap-2 numeric text-2xs text-fg-muted">
            <span className="inline-flex items-center gap-0.5">
              <ArrowDown aria-hidden className="size-3 text-fg-faint" />
              <span className="sr-only">{t('metrics.rx')}</span>
              {formatBitrate(rx ?? 0, { decimals: 1 })}
            </span>
            <span className="inline-flex items-center gap-0.5">
              <ArrowUp aria-hidden className="size-3 text-fg-faint" />
              <span className="sr-only">{t('metrics.tx')}</span>
              {formatBitrate(tx ?? 0, { decimals: 1 })}
            </span>
          </span>
        ) : null}
      </div>
    </div>
  )
})
