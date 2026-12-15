import type { NodeProps } from '@xyflow/react'
import { Archive } from 'lucide-react'
import { memo } from 'react'

import { StatusDot } from '@/components/data/StatusDot'
import { cn } from '@/lib/cn'

import type { TopoFlowNode } from '../../lib/types'
import { NodeA11yLabel } from './NodeA11yLabel'
import { NodeHandles } from './NodeHandles'
import { UsageMini } from './UsageMini'

/** Backup target: a dashed "vault" card with a violet spine and its fill level. */
export const BackupTargetNode = memo(function BackupTargetNode({
  data,
  selected,
  sourcePosition,
  targetPosition,
}: NodeProps<TopoFlowNode>) {
  const { topo, status } = data
  return (
    <div
      className={cn(
        'topo-node flex size-full items-center gap-2.5 rounded-lg border border-l-4 border-dashed border-l-chart-7 bg-surface-1 pr-3 pl-2.5 shadow-xs',
        selected ? 'border-accent ring-2 ring-accent/30' : 'border-line-strong',
      )}
    >
      <NodeHandles source={sourcePosition} target={targetPosition} />
      <span className="grid size-8 shrink-0 place-items-center rounded-md bg-surface-2 text-chart-7">
        <Archive aria-hidden className="size-4" />
      </span>
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <div className="flex items-center gap-1.5">
          {status ? <StatusDot status={status} size="sm" /> : null}
          <span className="truncate text-xs font-medium text-fg">{topo.label}</span>
        </div>
        <UsageMini pct={topo.data.usage_pct} />
        <NodeA11yLabel type="backup_target" status={status} />
      </div>
    </div>
  )
})
