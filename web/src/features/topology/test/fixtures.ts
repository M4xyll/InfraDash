/**
 * Graph builders for the topology unit tests (never imported by app code,
 * so they are not part of any bundle).
 */
import type { TopoEdge, TopoEdgeType, TopoNode, TopologyGraph } from '@/api/types'

/** A topology node with sensible defaults. */
export function topoNode(id: string, patch: Partial<TopoNode> = {}): TopoNode {
  const [type = 'server', ref = null] = id.includes(':') ? id.split(':') : [id, null]
  return {
    id,
    type: type as TopoNode['type'],
    ref_id: ref,
    label: id,
    sublabel: '',
    status: type === 'internet' || type === 'location' ? null : 'up',
    parent: null,
    data: {},
    ...patch,
  }
}

/** An edge with the server's id convention ("<type>:<source>-><target>"). */
export function topoEdge(
  type: TopoEdgeType,
  source: string,
  target: string,
  data: TopoEdge['data'] = {},
): TopoEdge {
  return { id: `${type}:${source}->${target}`, source, target, type, data }
}

export const GENERATED_AT = '2026-12-01T10:00:00Z'

/**
 * internet ─uplink→ server:a, server:b
 * location:paris ─contains→ server:a ─hosts→ vm:a1 ─hosts→ container:c1
 *                                     └hosts→ vm:a2
 * server:b ─storage→ storage_pool:p1 ; server:a ─backup→ backup_target:t1
 */
export function sampleGraph(): TopologyGraph {
  const nodes: TopoNode[] = [
    topoNode('internet', { label: 'Internet' }),
    topoNode('location:paris', { label: 'Paris', sublabel: 'Paris, FR' }),
    topoNode('server:a', {
      label: 'alpha',
      parent: 'location:paris',
      data: {
        primary_ip: '10.0.0.1',
        children_count: 2,
        agent_online: true,
        tags: ['prod', 'edge'],
      },
    }),
    topoNode('server:b', { label: 'bravo', status: 'down', data: { primary_ip: '10.0.0.2' } }),
    topoNode('vm:a1', { label: 'web-01', parent: 'server:a' }),
    topoNode('vm:a2', { label: 'db-01', parent: 'server:a', status: 'degraded' }),
    topoNode('container:c1', { label: 'nginx', parent: 'vm:a1' }),
    topoNode('storage_pool:p1', {
      label: 'tank',
      parent: 'server:b',
      status: null,
      data: { usage_pct: 41 },
    }),
    topoNode('backup_target:t1', { label: 'NAS', parent: 'location:paris', status: null }),
  ]
  const edges: TopoEdge[] = [
    topoEdge('uplink', 'internet', 'server:a', { rx_bps: 1_000, tx_bps: 2_000 }),
    topoEdge('uplink', 'internet', 'server:b'),
    topoEdge('contains', 'location:paris', 'server:a'),
    topoEdge('hosts', 'server:a', 'vm:a1'),
    topoEdge('hosts', 'server:a', 'vm:a2'),
    topoEdge('hosts', 'vm:a1', 'container:c1'),
    topoEdge('backup', 'server:a', 'backup_target:t1'),
    topoEdge('storage', 'server:b', 'storage_pool:p1'),
  ]
  return { nodes, edges, generated_at: GENERATED_AT }
}

/** Deterministic positions for every node of a graph (a simple grid). */
export function gridPositions(
  graph: TopologyGraph,
  step = 300,
): Map<string, { x: number; y: number }> {
  return new Map(
    graph.nodes.map((n, i) => [n.id, { x: (i % 4) * step, y: Math.floor(i / 4) * step }]),
  )
}
