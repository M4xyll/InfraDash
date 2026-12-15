import { Handle, Position } from '@xyflow/react'
import { memo } from 'react'

import { STACK_HANDLE } from '../../lib/constants'

/** Inline position of the list connector handle (bottom edge, `spine` px from the left). */
function spineStyle(spine: number) {
  return { left: spine }
}

/**
 * Invisible attachment points: edges need handles, but the topology is not
 * an editor, so they are neither visible nor connectable. Their side follows
 * the layout direction (set on the node by the store). List hosts (servers,
 * VMs) get one more source handle at the bottom-left, where the connector
 * of their indented list starts. The default source handle stays first:
 * edges without a handle id attach to the first one.
 */
export const NodeHandles = memo(function NodeHandles({
  source = Position.Bottom,
  target = Position.Top,
  spine,
}: {
  source?: Position
  target?: Position
  /** Connector offset of a list host (STACK_SPINE), if any. */
  spine?: number
}) {
  return (
    <>
      <Handle type="target" position={target} isConnectable={false} className="topo-handle" />
      <Handle type="source" position={source} isConnectable={false} className="topo-handle" />
      {spine === undefined ? null : (
        <Handle
          type="source"
          id={STACK_HANDLE}
          position={Position.Bottom}
          isConnectable={false}
          className="topo-handle"
          style={spineStyle(spine)}
        />
      )}
    </>
  )
})
