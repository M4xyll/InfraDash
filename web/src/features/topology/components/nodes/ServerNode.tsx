import type { NodeProps } from '@xyflow/react'
import { createElement, memo } from 'react'

import { assetIconFor } from '@/components/data/assetIcons'
import { StatusDot } from '@/components/data/StatusDot'
import { cn } from '@/lib/cn'
import { EMPTY_VALUE } from '@/lib/format'

import { useLowDetail } from '../../hooks/useLowDetail'
import { STACK_SPINE } from '../../lib/constants'
import { STATUS_STYLES, toneOf } from '../../lib/statusStyles'
import type { TopoFlowNode } from '../../lib/types'
import { AgentIndicator } from './AgentIndicator'
import { CollapseToggle } from './CollapseToggle'
import { NodeA11yLabel } from './NodeA11yLabel'
import { NodeHandles } from './NodeHandles'
import { ServerMetrics } from './ServerMetrics'
import { StatusTile } from './StatusTile'

/** Server card: status ring, name, primary IP, live CPU and rx/tx, agent, children. */
export const ServerNode = memo(function ServerNode({
  id,
  data,
  selected,
  sourcePosition,
  targetPosition,
}: NodeProps<TopoFlowNode>) {
  const lowDetail = useLowDetail()
  const { topo, status } = data
  const tone = toneOf(status)
  const address = topo.data.primary_ip ?? (topo.sublabel || null)

  return (
    <div
      className={cn(
        'topo-node flex size-full flex-col justify-between rounded-lg border bg-surface-1 py-3 shadow-sm',
        'transition-[border-color,box-shadow] duration-150',
        selected
          ? 'border-accent shadow-md ring-2 ring-accent/30'
          : cn(STATUS_STYLES[tone].border, 'hover:border-line-strong hover:shadow-md'),
      )}
    >
      <NodeHandles source={sourcePosition} target={targetPosition} spine={STACK_SPINE.server} />
      <div className="flex items-start gap-2.5 px-3">
        <StatusTile status={status} size={lowDetail ? 'lg' : 'md'}>
          {createElement(assetIconFor('server', topo.data.subtype))}
        </StatusTile>
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-1.5">
            <StatusDot status={status ?? 'unknown'} size="sm" pulse={false} />
            <span
              className={cn('truncate font-semibold text-fg', lowDetail ? 'text-md' : 'text-sm')}
            >
              {topo.label}
            </span>
          </div>
          <div
            className={cn(
              'mt-0.5 truncate font-mono text-2xs',
              address ? 'text-fg-subtle' : 'text-fg-faint',
            )}
          >
            {address ?? EMPTY_VALUE}
          </div>
          <NodeA11yLabel type="server" status={status} />
        </div>
        {lowDetail ? null : <AgentIndicator online={data.agentOnline} />}
      </div>
      {lowDetail ? null : (
        <div className="flex items-end gap-2 pr-3">
          <div className="min-w-0 flex-1">
            <ServerMetrics assetId={topo.ref_id} fallback={topo.data} />
          </div>
          {data.childCount > 0 ? (
            <CollapseToggle
              nodeId={id}
              collapsed={data.collapsed}
              childCount={data.childCount}
              hiddenCount={data.hiddenCount}
            />
          ) : null}
        </div>
      )}
    </div>
  )
})
