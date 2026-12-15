import type { TopologyInclude } from '@/api/types'

import { INCLUDE_KEYS } from './constants'
import { isDirection } from './layoutOptions'
import type { LayoutDirection } from './types'

/** Per-browser canvas preferences (localStorage, never secrets). */
export interface TopologyPrefs {
  include: Record<TopologyInclude, boolean>
  direction: LayoutDirection
  snapToGrid: boolean
  autosave: boolean
  minimap: boolean
}

/** Storage key under the "infradash." prefix. */
export const PREFS_STORAGE_KEY = 'topology.prefs'

export const DEFAULT_PREFS: TopologyPrefs = {
  include: { containers: true, backups: true, storage: true },
  direction: 'DOWN',
  snapToGrid: false,
  autosave: false,
  minimap: true,
}

/** Validates stored preferences field by field, falling back to defaults. */
export function parsePrefs(raw: unknown): TopologyPrefs {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return DEFAULT_PREFS
  const r = raw as Record<string, unknown>
  const include = { ...DEFAULT_PREFS.include }
  if (r.include && typeof r.include === 'object') {
    const inc = r.include as Record<string, unknown>
    for (const key of INCLUDE_KEYS) if (typeof inc[key] === 'boolean') include[key] = inc[key]
  }
  return {
    include,
    direction: isDirection(r.direction) ? r.direction : DEFAULT_PREFS.direction,
    snapToGrid: typeof r.snapToGrid === 'boolean' ? r.snapToGrid : DEFAULT_PREFS.snapToGrid,
    autosave: typeof r.autosave === 'boolean' ? r.autosave : DEFAULT_PREFS.autosave,
    minimap: typeof r.minimap === 'boolean' ? r.minimap : DEFAULT_PREFS.minimap,
  }
}

/** `include=` value of GET /topology/graph ("containers,backups,storage"). */
export function includeParam(include: Record<TopologyInclude, boolean>): string {
  return INCLUDE_KEYS.filter((key) => include[key]).join(',')
}
