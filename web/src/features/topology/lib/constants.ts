import type { TopoNodeType } from '@/api/types'

import type { LayoutDirection } from './types'

/**
 * Fixed node footprints. Nodes are rendered at exactly these sizes so ELK
 * can lay them out before the DOM measures anything, and so off-screen nodes
 * (onlyRenderVisibleElements) still have bounds.
 */
export const NODE_SIZE: Readonly<Record<TopoNodeType, { width: number; height: number }>> = {
  internet: { width: 160, height: 112 },
  location: { width: 272, height: 56 },
  server: { width: 256, height: 124 },
  vm: { width: 212, height: 40 },
  container: { width: 176, height: 30 },
  backup_target: { width: 216, height: 60 },
  storage_pool: { width: 216, height: 60 },
}

/** Snap grid: matches the 24 px graticule used across InfraDash surfaces. */
export const GRID_SIZE = 24

/** Node types whose containment children can be collapsed. */
export const COLLAPSIBLE_TYPES: ReadonlySet<TopoNodeType> = new Set(['location', 'server', 'vm'])

/**
 * Node types listed under their server instead of getting their own tree
 * layer: a server's VMs, containers and storage pools form an indented
 * list below it, which keeps the map compact (a wide row per layer would
 * not fit on any screen) and reads like the inventory tree.
 */
export const STACKABLE_TYPES: ReadonlySet<TopoNodeType> = new Set([
  'vm',
  'container',
  'storage_pool',
])

/** Geometry of the stacked lists, in px. */
export const STACK = {
  /** Offset of a server's depth-1 items from its left edge (top-down tree). */
  indent: 32,
  /** Extra offset per nesting level (containers under a VM). */
  nestedIndent: 24,
  /** Vertical gap between two items. */
  gap: 8,
  /** ELK keeps a full layer gap before the list; pull it closer to its server. */
  lift: 36,
} as const

/** Connector ("spine") x offset of the list hosts, half their items' indent. */
export const STACK_SPINE: Partial<Record<TopoNodeType, number>> = {
  server: STACK.indent / 2,
  vm: STACK.nestedIndent / 2,
}

/** ELK spacing between two layers (internet → locations → servers → lists). */
export const LAYER_GAP: Readonly<Record<LayoutDirection, number>> = { DOWN: 76, RIGHT: 112 }

/**
 * Wrapped server rows: a location with many servers lays them out as a grid
 * of rows instead of one endless row (see grid.ts).
 */
export const GRID = {
  /** Rows of up to this many servers are never wrapped. */
  threshold: 8,
  /** Gap between two server columns: the connectors run down its middle. */
  slotGap: 56,
  /** Gap between two wrapped rows: the connectors turn into servers there. */
  laneGap: 64,
} as const

/** Id of the extra source handle the list connector starts from. */
export const STACK_HANDLE = 'stack'

/** Node types backed by an asset (link to /assets/:id, live metrics). */
export const ASSET_TYPES: ReadonlySet<TopoNodeType> = new Set(['server', 'vm', 'container'])

/** `PUT /topology/layouts/{id}` accepts at most this many positions. */
export const MAX_SAVED_POSITIONS = 10_000

/** Quiet period before an autosave PUT. */
export const AUTOSAVE_DELAY_MS = 1_500

/** Below this zoom, nodes drop secondary details (fewer DOM nodes, calmer map). */
export const LOW_DETAIL_ZOOM = 0.5

/** Above this many visible nodes the auto-arrange animation is skipped. */
export const MAX_ANIMATED_NODES = 900

/** Duration of the auto-arrange animation. */
export const ARRANGE_ANIMATION_MS = 520

/** Zoom used when focusing a node (search, double-click). */
export const FOCUS_ZOOM = 1.15

/** Graph includes offered by the toolbar (`include=` of GET /topology/graph). */
export const INCLUDE_KEYS = ['containers', 'backups', 'storage'] as const
