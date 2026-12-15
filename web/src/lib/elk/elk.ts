import type { ELK, ElkExtendedEdge, ElkNode, LayoutOptions } from 'elkjs/lib/elk-api'
// The GWT-compiled ELK worker is shipped as a static asset and started as a
// same-origin classic worker: layout never blocks the main thread and the CSP
// stays strict (worker-src 'self'; no eval in elkjs).
import elkWorkerUrl from 'elkjs/lib/elk-worker.min.js?url'

export type { ElkExtendedEdge, ElkNode, LayoutOptions }

let elkPromise: Promise<ELK> | null = null

/** Lazily loads elkjs and starts its Web Worker (once per page). */
export function getElk(): Promise<ELK> {
  elkPromise ??= import('elkjs/lib/elk-api').then(
    ({ default: ElkConstructor }) =>
      new ElkConstructor({ workerFactory: () => new Worker(elkWorkerUrl, { name: 'elk-layout' }) }),
  )
  return elkPromise
}

/** Sensible defaults for an infrastructure tree (top-down layered layout). */
export const DEFAULT_ELK_OPTIONS: LayoutOptions = {
  'elk.algorithm': 'layered',
  'elk.direction': 'DOWN',
  'elk.edgeRouting': 'ORTHOGONAL',
  'elk.layered.spacing.nodeNodeBetweenLayers': '72',
  'elk.spacing.nodeNode': '36',
  'elk.layered.nodePlacement.strategy': 'BRANDES_KOEPF',
  'elk.hierarchyHandling': 'INCLUDE_CHILDREN',
}

/**
 * Computes a layout in the ELK worker. Root `layoutOptions` default to
 * DEFAULT_ELK_OPTIONS (overridable per call).
 */
export async function layoutGraph<T extends ElkNode>(graph: T, options: LayoutOptions = {}) {
  const elk = await getElk()
  return elk.layout({
    ...graph,
    layoutOptions: { ...DEFAULT_ELK_OPTIONS, ...graph.layoutOptions, ...options },
  })
}

/** Stops the worker (e.g. when leaving the topology page for good). */
export async function terminateElk(): Promise<void> {
  if (!elkPromise) return
  const elk = await elkPromise
  elk.terminateWorker()
  elkPromise = null
}
