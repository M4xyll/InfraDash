import { useReactFlow } from '@xyflow/react'
import { useCallback, useEffect, useRef } from 'react'

import { useMediaQuery } from '@/lib/hooks/useMediaQuery'

import { FOCUS_ZOOM, NODE_SIZE } from '../lib/constants'
import type { TopoFlowEdge, TopoFlowNode } from '../lib/types'
import type { TopologyStore } from '../state/topologyStore'

const WAIT_FOR_NODE_MS = 10_000

/**
 * Centres the viewport on a node and selects it. A node hidden inside a
 * collapsed subtree is revealed first; the camera moves once ELK has placed
 * it.
 */
export function useFocusNode(store: TopologyStore): (id: string, zoom?: number) => void {
  const rf = useReactFlow<TopoFlowNode, TopoFlowEdge>()
  const reducedMotion = useMediaQuery('(prefers-reduced-motion: reduce)')
  const pending = useRef<(() => void) | null>(null)

  useEffect(() => {
    const ref = pending
    return () => ref.current?.()
  }, [])

  return useCallback(
    (id: string, zoom?: number) => {
      pending.current?.()
      pending.current = null
      const tryFocus = (): boolean => {
        const node = store.getState().nodes.find((n) => n.id === id)
        if (!node) return false
        const size = NODE_SIZE[node.type]
        void rf.setCenter(node.position.x + size.width / 2, node.position.y + size.height / 2, {
          zoom: zoom ?? Math.max(rf.getZoom(), FOCUS_ZOOM),
          duration: reducedMotion ? 0 : 480,
        })
        store.selectOnly(id)
        return true
      }
      if (tryFocus()) return
      store.reveal(id)
      if (tryFocus()) return
      const unsubscribe = store.subscribe(() => {
        if (tryFocus()) stop()
      })
      const timer = window.setTimeout(() => stop(), WAIT_FOR_NODE_MS)
      const stop = () => {
        unsubscribe()
        window.clearTimeout(timer)
        pending.current = null
      }
      pending.current = stop
    },
    [reducedMotion, rf, store],
  )
}
