import { useReactFlow } from '@xyflow/react'
import { useCallback, useEffect, useEffectEvent, useRef } from 'react'
import { useTranslation } from 'react-i18next'

import { notify } from '@/components/ui/toast'
import { layoutGraph } from '@/lib/elk/elk'

import { interpolatePositions, runAnimation } from '../lib/animate'
import { ARRANGE_ANIMATION_MS, MAX_ANIMATED_NODES } from '../lib/constants'
import { fromElkResult, toElkGraph } from '../lib/elkGraph'
import { fallbackPositions } from '../lib/fallbackLayout'
import type { TopoFlowEdge, TopoFlowNode, XY } from '../lib/types'
import { selectArrangeRequest } from '../state/selectors'
import { useTopologyStore } from '../state/storeContext'
import type { TopologyState, TopologyStore } from '../state/topologyStore'

/** Padding used whenever the canvas fits the graph. */
export const FIT_PADDING = 0.12

const selectMissing = (s: TopologyState) => s.missing

export interface AutoLayoutApi {
  /** Re-arranges every visible node with ELK (animated unless reduced motion). */
  arrange: () => Promise<void>
  /** Ends a running arrange animation at its target (e.g. when a drag starts). */
  finishAnimation: () => void
}

/**
 * Drives ELK: places nodes that have no position yet (merging with the known
 * arrangement), and runs full re-arranges on demand or after a direction
 * change. Layout runs in the foundation's same-origin worker; if it fails, a
 * simple tiered layout keeps the map usable.
 */
export function useAutoLayout(store: TopologyStore, animate: boolean): AutoLayoutApi {
  const rf = useReactFlow<TopoFlowNode, TopoFlowEdge>()
  const { t } = useTranslation('topology')
  /** Running arrange animation: `finish` jumps to the end, `cancel` drops it. */
  const animationRef = useRef<{ finish: () => void; cancel: () => void } | null>(null)
  const failedRef = useRef(false)
  const handledRequest = useRef(0)
  const missing = useTopologyStore(selectMissing)
  const arrangeRequest = useTopologyStore(selectArrangeRequest)

  const compute = useCallback(async (): Promise<Map<string, XY> | null> => {
    const { model, subset, direction } = store.getState()
    if (!model || !subset || subset.order.length === 0) return null
    try {
      const input = toElkGraph(model, subset.order, subset.edges, direction)
      const result = await layoutGraph(input.graph)
      return fromElkResult(result, input.blocks, direction, input.grids)
    } catch {
      if (!failedRef.current) {
        failedRef.current = true
        notify.warning(t('canvas.layoutFailed'), t('canvas.layoutFailedHint'))
      }
      return fallbackPositions(model, subset.order, direction)
    }
  }, [store, t])

  const arrange = useCallback(async () => {
    animationRef.current?.finish()
    store.setBusy(true)
    const computed = await compute()
    store.setBusy(false)
    if (!computed) return
    const from = new Map(store.getState().nodes.map((n) => [n.id, n.position]))
    let cancel: (() => void) | null = null
    const done = () => {
      cancel?.()
      animationRef.current = null
      store.applyComputed(computed, 'replace', true)
      void rf.fitView({ padding: FIT_PADDING, duration: animate ? 420 : 0 })
    }
    if (!animate || computed.size > MAX_ANIMATED_NODES) {
      done()
      return
    }
    cancel = runAnimation(
      ARRANGE_ANIMATION_MS,
      (progress) => store.showTransient(interpolatePositions(from, computed, progress)),
      done,
    )
    const stop = cancel
    animationRef.current = { finish: done, cancel: stop }
  }, [animate, compute, rf, store])

  const placeMissing = useEffectEvent(() => compute())
  useEffect(() => {
    if (missing.length === 0) return
    let cancelled = false
    store.setBusy(true)
    void placeMissing().then((computed) => {
      if (cancelled) return
      store.setBusy(false)
      if (computed) store.applyComputed(computed, 'merge', false)
    })
    return () => {
      cancelled = true
      store.setBusy(false)
    }
  }, [missing, store])

  const runRequested = useEffectEvent(() => void arrange())
  useEffect(() => {
    if (arrangeRequest === handledRequest.current) return
    handledRequest.current = arrangeRequest
    runRequested()
  }, [arrangeRequest])

  useEffect(() => {
    const animation = animationRef
    return () => animation.current?.cancel()
  }, [])

  const finishAnimation = useCallback(() => animationRef.current?.finish(), [])
  return { arrange, finishAnimation }
}
