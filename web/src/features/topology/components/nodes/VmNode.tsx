import type { NodeProps } from '@xyflow/react'
import { createElement, memo } from 'react'

import { assetIconFor } from '@/components/data/assetIcons'
import { StatusDot } from '@/components/data/StatusDot'
import { cn } from '@/lib/cn'

import { useLowDetail } from '../../hooks/useLowDetail'
import { STACK_SPINE } from '../../lib/constants'
import { STATUS_STYLES, toneOf } from '../../lib/statusStyles'
import type { TopoFlowNode } from '../../lib/types'
import { CollapseToggle } from './CollapseToggle'
import { NodeA11yLabel } from './NodeA11yLabel'
import { NodeHandles } from './NodeHandles'

/** Compact pill for a virtual machine (status, name, address, containers). */
export const VmNode = memo(function VmNode({
  id,
  data,
  selected,
  sourcePosition,
  targetPosition,
}: NodeProps<TopoFlowNode>) {
  const lowDetail = useLowDetail()
  const { topo, status } = data
  const address = topo.data.primary_ip ?? (topo.sublabel || null)
  return (
    <div
      className={cn(
        'topo-node flex size-full items-center gap-2 rounded-full border bg-surface-1 pr-1.5 pl-3 shadow-xs',
        'transition-[border-color,box-shadow] duration-150',
        selected
          ? 'border-accent ring-2 ring-accent/30'
          : cn(STATUS_STYLES[toneOf(status)].border, 'hover:border-line-strong'),
      )}
    >
      <NodeHandles source={sourcePosition} target={targetPosition} spine={STACK_SPINE.vm} />
      <StatusDot status={status ?? 'unknown'} size="md" />
      {createElement(assetIconFor('vm', topo.data.subtype), {
        'aria-hidden': true,
        className: 'size-3.5 shrink-0 text-fg-subtle',
      })}
      <div className="min-w-0 flex-1 leading-tight">
        <div className="truncate text-xs font-medium text-fg">{topo.label}</div>
        {lowDetail || !address ? null : (
          <div className="truncate font-mono text-2xs text-fg-subtle">{address}</div>
        )}
        <NodeA11yLabel type="vm" status={status} />
      </div>
      {data.childCount > 0 && !lowDetail ? (
        <CollapseToggle
          nodeId={id}
          collapsed={data.collapsed}
          childCount={data.childCount}
          hiddenCount={data.hiddenCount}
          className="rounded-full"
        />
      ) : null}
    </div>
  )
})
