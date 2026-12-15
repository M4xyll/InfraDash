import { Position, getSmoothStepPath, type EdgeProps } from '@xyflow/react'
import { memo } from 'react'

import { elbowPath, gutterPath } from '../../lib/paths'
import type { TopoFlowEdge } from '../../lib/types'

/**
 * Containment and dependency edges. The stroke encodes the relation:
 * contains/hosts solid, backup dashed, storage dotted (topology.css). Edges
 * into a list item are elbows off the parent's connector; edges into a
 * wrapped row's far lanes run down its gutters.
 */
export const LinkEdge = memo(function LinkEdge({
  id,
  sourceX,
  sourceY,
  targetX,
  targetY,
  sourcePosition,
  targetPosition,
  data,
}: EdgeProps<TopoFlowEdge>) {
  const gap = data?.stackGap ?? null
  const gutter = data?.gutter ?? null
  const direction = targetPosition === Position.Left ? 'RIGHT' : 'DOWN'
  const path =
    (gap === null ? null : elbowPath(sourceX, sourceY, targetX, targetY, gap)) ??
    (gutter === null
      ? null
      : gutterPath(sourceX, sourceY, targetX, targetY, gutter, direction)?.path) ??
    getSmoothStepPath({
      sourceX,
      sourceY,
      sourcePosition,
      targetX,
      targetY,
      targetPosition,
      borderRadius: 12,
      offset: 16,
    })[0]
  const type = data?.topo.type ?? 'contains'
  return <path id={id} d={path} className={`topo-link topo-link-${type}`} />
})
