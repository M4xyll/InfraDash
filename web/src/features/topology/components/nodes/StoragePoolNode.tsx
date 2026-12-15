import type { NodeProps } from '@xyflow/react'
import { Database } from 'lucide-react'
import { memo } from 'react'

import { StatusDot } from '@/components/data/StatusDot'
import { cn } from '@/lib/cn'

import type { TopoFlowNode } from '../../lib/types'
import { NodeA11yLabel } from './NodeA11yLabel'
import { NodeHandles } from './NodeHandles'
import { UsageMini } from './UsageMini'

/** Storage pool: a stack of disks (layered card) with its fill level. */
export const StoragePoolNode = memo(function StoragePoolNode({
  data,
  selected,
  sourcePosition,
  targetPosition,
}: NodeProps<TopoFlowNode>) {
  const { topo, status } = data
  return (
    <div className="topo-node relative size-full">
      <NodeHandles source={sourcePosition} target={targetPosition} />
      <span
        aria-hidden
        className="absolute inset-x-4 -bottom-2 h-4 rounded-b-lg border border-t-0 border-line bg-surface-2"
      />
      <span
        aria-hidden
        className="absolute inset-x-2 -bottom-1 h-4 rounded-b-lg border border-t-0 border-line bg-surface-2"
      />
      <div
        className={cn(
          'relative flex size-full items-center gap-2.5 rounded-lg border bg-surface-1 px-3 shadow-xs',
          selected ? 'border-accent ring-2 ring-accent/30' : 'border-line hover:border-line-strong',
        )}
      >
        <span className="grid size-8 shrink-0 place-items-center rounded-[50%/38%] bg-surface-2 text-chart-3">
          <Database aria-hidden className="size-4" />
        </span>
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <div className="flex items-center gap-1.5">
            {status ? <StatusDot status={status} size="sm" /> : null}
            <span className="truncate text-xs font-medium text-fg">{topo.label}</span>
          </div>
          <UsageMini pct={topo.data.usage_pct} />
          <NodeA11yLabel type="storage_pool" status={status} />
        </div>
      </div>
    </div>
  )
})
