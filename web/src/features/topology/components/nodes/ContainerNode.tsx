import type { NodeProps } from '@xyflow/react'
import { Container } from 'lucide-react'
import { memo } from 'react'

import { StatusDot } from '@/components/data/StatusDot'
import { cn } from '@/lib/cn'

import type { TopoFlowNode } from '../../lib/types'
import { NodeA11yLabel } from './NodeA11yLabel'
import { NodeHandles } from './NodeHandles'

/** Small chip for a container. */
export const ContainerNode = memo(function ContainerNode({
  data,
  selected,
  sourcePosition,
  targetPosition,
}: NodeProps<TopoFlowNode>) {
  const { topo, status } = data
  return (
    <div
      className={cn(
        'topo-node flex size-full items-center gap-1.5 rounded-md border bg-surface-2 px-2',
        'transition-[border-color] duration-150',
        selected
          ? 'border-accent ring-2 ring-accent/30'
          : status === 'down'
            ? 'border-down/50'
            : 'border-line-subtle hover:border-line-strong',
      )}
    >
      <NodeHandles source={sourcePosition} target={targetPosition} />
      <StatusDot status={status ?? 'unknown'} size="sm" />
      <Container aria-hidden className="size-3 shrink-0 text-fg-subtle" />
      <span className="min-w-0 flex-1 truncate text-2xs font-medium text-fg-muted">
        {topo.label}
      </span>
      <NodeA11yLabel type="container" status={status} />
    </div>
  )
})
