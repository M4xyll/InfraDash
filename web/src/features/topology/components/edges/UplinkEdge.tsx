import {
  EdgeLabelRenderer,
  Position,
  getSmoothStepPath,
  useInternalNode,
  type EdgeProps,
} from '@xyflow/react'
import { ArrowDown, ArrowUp } from 'lucide-react'
import { memo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'
import { formatBitrate } from '@/lib/format'

import { useLiveSample } from '../../hooks/useLiveSample'
import { gutterPath } from '../../lib/paths'
import { uplinkVisual } from '../../lib/throughput'
import type { TopoFlowEdge, TopoFlowNode } from '../../lib/types'

/**
 * Internet → server uplink. Dashes flow from the internet towards the
 * server; their thickness and speed follow live throughput (log scale).
 * Hovering shows rx/tx. A down server's uplink turns red and stops.
 */
export const UplinkEdge = memo(function UplinkEdge({
  id,
  target,
  sourceX,
  sourceY,
  targetX,
  targetY,
  sourcePosition,
  targetPosition,
  data,
}: EdgeProps<TopoFlowEdge>) {
  const { t } = useTranslation('topology')
  const [hovered, setHovered] = useState(false)
  const live = useLiveSample(data?.liveAssetId ?? null)
  const targetNode = useInternalNode<TopoFlowNode>(target)
  const down = targetNode?.data.status === 'down'

  const rx = live?.net_rx_bps ?? data?.topo.data.rx_bps ?? 0
  const tx = live?.net_tx_bps ?? data?.topo.data.tx_bps ?? 0
  const visual = uplinkVisual(rx, tx)
  const gutter = data?.gutter ?? null
  const direction = targetPosition === Position.Left ? 'RIGHT' : 'DOWN'
  const routed =
    gutter === null ? null : gutterPath(sourceX, sourceY, targetX, targetY, gutter, direction)
  const [path, labelX, labelY] = routed
    ? [routed.path, routed.labelX, routed.labelY]
    : getSmoothStepPath({
        sourceX,
        sourceY,
        sourcePosition,
        targetX,
        targetY,
        targetPosition,
        borderRadius: 14,
        offset: 20,
      })

  return (
    <>
      <path d={path} className="topo-uplink-track" style={{ strokeWidth: visual.width + 3 }} />
      <path
        id={id}
        d={path}
        className={cn('topo-uplink-flow', visual.idle && 'is-idle', down && 'is-down')}
        style={{ strokeWidth: visual.width, animationDuration: `${visual.durationSec}s` }}
      />
      <path
        d={path}
        className="topo-edge-hit"
        strokeWidth={16}
        onMouseEnter={() => setHovered(true)}
        onMouseLeave={() => setHovered(false)}
      />
      {hovered ? (
        <EdgeLabelRenderer>
          <div
            role="tooltip"
            className="pointer-events-none absolute z-raised flex items-center gap-2 rounded-md border border-line bg-surface-3 px-2 py-1 numeric text-2xs text-fg shadow-md"
            style={{ transform: `translate(-50%, -50%) translate(${labelX}px, ${labelY}px)` }}
          >
            <span className="inline-flex items-center gap-0.5">
              <ArrowDown aria-hidden className="size-3 text-fg-subtle" />
              <span className="sr-only">{t('metrics.rx')}</span>
              {formatBitrate(rx, { decimals: 1 })}
            </span>
            <span className="inline-flex items-center gap-0.5">
              <ArrowUp aria-hidden className="size-3 text-fg-subtle" />
              <span className="sr-only">{t('metrics.tx')}</span>
              {formatBitrate(tx, { decimals: 1 })}
            </span>
          </div>
        </EdgeLabelRenderer>
      ) : null}
    </>
  )
})
