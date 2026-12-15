import { useReactFlow } from '@xyflow/react'
import { useEffect, useRef } from 'react'

import type { TopoFlowEdge, TopoFlowNode } from '../lib/types'
import { selectViewEpoch } from '../state/selectors'
import { useTopologyStore } from '../state/storeContext'
import type { TopologyState, TopologyStore } from '../state/topologyStore'
import { FIT_PADDING } from './useAutoLayout'

const selectReady = (s: TopologyState) => s.nodes.length > 0 && s.missing.length === 0

/**
 * Once per view epoch (layout loaded, filter changed), restores the saved
 * viewport or fits the graph, but only after every visible node has a
 * position, so the first frame the user sees is already framed.
 */
export function useViewportSync(store: TopologyStore): void {
  const rf = useReactFlow<TopoFlowNode, TopoFlowEdge>()
  const epoch = useTopologyStore(selectViewEpoch)
  const ready = useTopologyStore(selectReady)
  const applied = useRef(-1)

  useEffect(() => {
    if (!ready || applied.current === epoch) return
    applied.current = epoch
    const viewport = store.getState().viewport
    if (viewport) void rf.setViewport(viewport)
    else void rf.fitView({ padding: FIT_PADDING, maxZoom: 1.1 })
  }, [epoch, ready, rf, store])
}
