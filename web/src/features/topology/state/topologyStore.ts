import type { NodeChangeset, Viewport } from '@xyflow/react'

import type { AssetStatus, TopologyGraph } from '@/api/types'

import { filterCollapsed, toggleCollapsed, type VisibleSubset } from '../lib/collapse'
import { mergePositions } from '../lib/layoutMerge'
import { buildModel, type GraphModel } from '../lib/model'
import { applyMoves, settledMoves } from '../lib/moves'
import { insertIntoStacks } from '../lib/stacking'
import { buildFlowElements } from '../lib/transform'
import type {
  AgentOverride,
  LayoutDirection,
  PositionMap,
  StatusOverride,
  TopoFlowEdge,
  TopoFlowNode,
  XY,
} from '../lib/types'

/** Snapshot of the canvas state (replaced, never mutated). */
export interface TopologyState {
  model: GraphModel | null
  subset: VisibleSubset | null
  collapsed: ReadonlySet<string>
  direction: LayoutDirection
  /** Every known position, including nodes hidden by collapse or filters. */
  positions: PositionMap
  nodes: TopoFlowNode[]
  edges: TopoFlowEdge[]
  /** Visible nodes still waiting for an ELK position. */
  missing: readonly string[]
  statusOverrides: ReadonlyMap<string, StatusOverride>
  agentOverrides: ReadonlyMap<string, AgentOverride>
  matches: ReadonlySet<string>
  /** Nodes placed by the last merge (fade in), cleared shortly after. */
  fresh: ReadonlySet<string>
  /** The arrangement differs from the loaded/saved one. */
  dirty: boolean
  /** Bumped on each user change to the arrangement (autosave trigger). */
  revision: number
  /** Bumped when a full re-arrange is requested (direction change). */
  arrangeRequest: number
  /** Bumped on every loadArrangement (the canvas re-fits once per epoch). */
  viewEpoch: number
  /** Viewport to restore for the current epoch (null: fit the graph). */
  viewport: Viewport | null
  /** An ELK pass or an arrange animation is running. */
  busy: boolean
}

/** Arrangement applied by loadArrangement (a saved layout or the automatic one). */
export interface Arrangement {
  positions: PositionMap
  direction: LayoutDirection
  collapsed: readonly string[]
  viewport: Viewport | null
}

type Listener = () => void

const EMPTY_SET: ReadonlySet<string> = new Set()
/** How long merged nodes keep their fade-in class. */
const FRESH_MS = 700
const EMPTY_MAP = new Map<string, never>()

/**
 * External store of the topology canvas. It owns the arrangement (positions,
 * collapse, direction) and derives React Flow nodes/edges from the graph, so
 * graph refetches, realtime patches and drags all go through one place and
 * unchanged nodes keep their identity (React Flow re-renders only changes).
 */
export class TopologyStore {
  private state: TopologyState
  private readonly listeners = new Set<Listener>()
  private deferredModel: GraphModel | null = null
  private lastGraph: TopologyGraph | null = null
  private freshTimer: ReturnType<typeof setTimeout> | null = null

  constructor(direction: LayoutDirection = 'DOWN') {
    this.state = {
      model: null,
      subset: null,
      collapsed: EMPTY_SET,
      direction,
      positions: EMPTY_MAP,
      nodes: [],
      edges: [],
      missing: [],
      statusOverrides: EMPTY_MAP,
      agentOverrides: EMPTY_MAP,
      matches: EMPTY_SET,
      fresh: EMPTY_SET,
      dirty: false,
      revision: 0,
      arrangeRequest: 0,
      viewEpoch: 0,
      viewport: null,
      busy: false,
    }
  }

  getState = (): TopologyState => this.state

  subscribe = (listener: Listener): (() => void) => {
    this.listeners.add(listener)
    return () => {
      this.listeners.delete(listener)
    }
  }

  /**
   * New graph from the API. Unchanged nodes keep their identity (no
   * re-render); applying it waits while a node is being dragged.
   */
  setGraph(graph: TopologyGraph): void {
    if (graph === this.lastGraph) return
    this.lastGraph = graph
    const model = buildModel(graph, this.deferredModel ?? this.state.model)
    if (this.state.nodes.some((n) => n.dragging)) {
      this.deferredModel = model
      return
    }
    this.deferredModel = null
    this.update(this.withModel(model))
  }

  /** State patch installing a new graph model (drops overrides it already reflects). */
  private withModel(model: GraphModel): Partial<TopologyState> {
    return {
      model,
      subset: null,
      statusOverrides: pruneOverrides(this.state.statusOverrides, model),
      agentOverrides: pruneOverrides(this.state.agentOverrides, model),
    }
  }

  /** Replaces the arrangement (layout switch, reset). Clears the dirty flag. */
  loadArrangement(arrangement: Arrangement): void {
    this.update({
      positions: arrangement.positions,
      direction: arrangement.direction,
      collapsed: new Set(arrangement.collapsed),
      subset: null,
      dirty: false,
      viewEpoch: this.state.viewEpoch + 1,
      viewport: arrangement.viewport,
    })
  }

  toggleCollapse(id: string): void {
    this.update({ collapsed: toggleCollapsed(this.state.collapsed, id), subset: null }, true)
  }

  /** Expands every collapsed ancestor of `id` so it becomes visible. */
  reveal(id: string): void {
    const { model, collapsed } = this.state
    if (!model) return
    const next = new Set(collapsed)
    let current = model.parentOf.get(id) ?? null
    while (current) {
      next.delete(current)
      current = model.parentOf.get(current) ?? null
    }
    if (next.size !== collapsed.size) this.update({ collapsed: next, subset: null }, true)
  }

  /** Selects exactly one node (null clears the selection). */
  selectOnly(id: string | null): void {
    let changed = false
    const nodes = this.state.nodes.map((node) => {
      const selected = node.id === id
      if (Boolean(node.selected) === selected) return node
      changed = true
      return { ...node, selected }
    })
    if (changed) this.emit({ ...this.state, nodes })
  }

  /** Switches direction and asks for a full re-arrange. */
  setDirection(direction: LayoutDirection): void {
    if (direction === this.state.direction) return
    this.update({ direction, arrangeRequest: this.state.arrangeRequest + 1 }, true)
  }

  /**
   * React Flow changes (selection, measurement, drag frames). Settled moves
   * (drag end, arrow keys) become part of the arrangement; a graph that
   * arrived during the drag is applied then.
   */
  applyNodeChanges = (changes: NodeChangeset<TopoFlowNode>): void => {
    const nodes = changes.applyTo(this.state.nodes)
    const moves = settledMoves(changes)
    const deferred = moves.size > 0 ? this.deferredModel : null
    const positions =
      moves.size > 0
        ? applyMoves(this.state.model, this.state.collapsed, this.state.positions, moves)
        : null
    if (!positions && !deferred) {
      this.emit({ ...this.state, nodes })
      return
    }
    this.deferredModel = null
    // The applied nodes are the "previous" ones of the rebuild (keeps selection, measurements).
    this.state = { ...this.state, nodes }
    this.update(
      {
        ...(positions ? { positions } : {}),
        ...(deferred ? this.withModel(deferred) : {}),
      },
      positions !== null,
    )
  }

  /**
   * Applies an ELK result. `merge` places only nodes without a position
   * (anchored to their positioned ancestors, slotted into their server's
   * list); `replace` re-arranges every node of the current graph and keeps
   * positions of nodes outside it.
   */
  applyComputed(computed: PositionMap, mode: 'merge' | 'replace', userChange: boolean): void {
    const { model, subset, positions } = this.state
    if (!model || !subset) return
    const next = new Map(positions)
    if (mode === 'replace') {
      for (const node of model.nodes) next.delete(node.id)
      for (const [id, xy] of computed) next.set(id, xy)
    } else {
      const merged = mergePositions({
        ids: subset.order,
        parentOf: model.parentOf,
        known: positions,
        computed,
      })
      const fresh = new Set<string>()
      for (const [id, xy] of merged) {
        if (positions.has(id)) continue
        next.set(id, xy)
        fresh.add(id)
      }
      // The very first placement is not an "arrival": no fade for the whole map.
      if (this.state.nodes.length > 0 && fresh.size > 0) {
        const fitted = insertIntoStacks(model, subset.ids, next, fresh)
        this.update({ positions: fitted, fresh }, userChange)
        this.clearFreshSoon()
        return
      }
    }
    this.update({ positions: next }, userChange)
  }

  private clearFreshSoon(): void {
    if (this.freshTimer) clearTimeout(this.freshTimer)
    this.freshTimer = setTimeout(() => {
      this.freshTimer = null
      if (this.state.fresh.size > 0) this.update({ fresh: EMPTY_SET })
    }, FRESH_MS)
  }

  /** Stops timers (page unmount). */
  dispose(): void {
    if (this.freshTimer) clearTimeout(this.freshTimer)
    this.freshTimer = null
    this.listeners.clear()
  }

  /** Moves rendered nodes without touching the arrangement (animation frames). */
  showTransient(frame: ReadonlyMap<string, XY>): void {
    const nodes = this.state.nodes.map((node) => {
      const position = frame.get(node.id)
      return position ? { ...node, position } : node
    })
    this.emit({ ...this.state, nodes })
  }

  setStatus(nodeId: string, status: AssetStatus, at: number): void {
    const statusOverrides = new Map(this.state.statusOverrides)
    statusOverrides.set(nodeId, { status, at })
    this.update({ statusOverrides })
  }

  setAgent(assetId: string, online: boolean, at: number): void {
    const agentOverrides = new Map(this.state.agentOverrides)
    agentOverrides.set(assetId, { online, at })
    this.update({ agentOverrides })
  }

  setMatches(matches: ReadonlySet<string>): void {
    if (sameSet(matches, this.state.matches)) return
    this.update({ matches })
  }

  /** Asks the canvas to fit the graph again once it is laid out (new filter). */
  requestFit(): void {
    this.emit({ ...this.state, viewEpoch: this.state.viewEpoch + 1, viewport: null })
  }

  setBusy(busy: boolean): void {
    if (busy !== this.state.busy) this.emit({ ...this.state, busy })
  }

  /** The arrangement of `revision` was saved (later edits stay dirty). */
  markSaved(revision: number): void {
    if (this.state.dirty && this.state.revision === revision) {
      this.emit({ ...this.state, dirty: false })
    }
  }

  private update(partial: Partial<TopologyState>, userChange = false): void {
    const draft: TopologyState = { ...this.state, ...partial }
    if (userChange) {
      draft.dirty = true
      draft.revision = this.state.revision + 1
    }
    this.emit(rebuild(draft, this.state))
  }

  private emit(next: TopologyState): void {
    this.state = next
    this.listeners.forEach((l) => l())
  }
}

/** Recomputes the visible subset (when invalidated) and the flow elements. */
function rebuild(draft: TopologyState, previous: TopologyState): TopologyState {
  if (!draft.model) return { ...draft, subset: null, nodes: [], edges: [], missing: [] }
  const subset = draft.subset ?? filterCollapsed(draft.model, draft.collapsed)
  const { nodes, edges, missing } = buildFlowElements(draft.model, subset, {
    direction: draft.direction,
    collapsed: draft.collapsed,
    positions: draft.positions,
    statusOverrides: draft.statusOverrides,
    agentOverrides: draft.agentOverrides,
    matches: draft.matches,
    fresh: draft.fresh,
    previousNodes: new Map(previous.nodes.map((n) => [n.id, n])),
    previousEdges: new Map(previous.edges.map((e) => [e.id, e])),
  })
  // Same pending ids → same array, so layout effects keyed on it do not restart.
  const stableMissing =
    missing.length === previous.missing.length &&
    missing.every((id, i) => previous.missing[i] === id)
      ? previous.missing
      : missing
  return { ...draft, subset, nodes, edges, missing: stableMissing }
}

/** Drops overrides the new graph already reflects (keeps the maps small). */
function pruneOverrides<T extends { at: number }>(
  overrides: ReadonlyMap<string, T>,
  model: GraphModel,
): ReadonlyMap<string, T> {
  if (overrides.size === 0) return overrides
  const next = new Map<string, T>()
  for (const [id, value] of overrides) if (value.at >= model.generatedAt) next.set(id, value)
  return next
}

function sameSet(a: ReadonlySet<string>, b: ReadonlySet<string>): boolean {
  if (a.size !== b.size) return false
  for (const value of a) if (!b.has(value)) return false
  return true
}
