import type { LayoutDirection } from './types'

/** What a saved layout remembers besides positions and viewport (`options`). */
export interface LayoutViewOptions {
  direction: LayoutDirection
  /** Collapsed node ids. */
  collapsed: string[]
}

const MAX_COLLAPSED = 5_000

/**
 * Reads `TopologyLayout.options` defensively: the field is free-form JSON
 * that other clients (or older versions) may have written.
 */
export function parseLayoutOptions(options: unknown): Partial<LayoutViewOptions> {
  if (!options || typeof options !== 'object' || Array.isArray(options)) return {}
  const record = options as Record<string, unknown>
  const out: Partial<LayoutViewOptions> = {}
  if (isDirection(record.direction)) out.direction = record.direction
  if (Array.isArray(record.collapsed)) {
    out.collapsed = record.collapsed
      .filter((id): id is string => typeof id === 'string' && id.length > 0)
      .slice(0, MAX_COLLAPSED)
  }
  return out
}

/** `options` payload of POST/PUT /topology/layouts. */
export function serializeLayoutOptions(view: LayoutViewOptions): Record<string, unknown> {
  return { direction: view.direction, collapsed: view.collapsed.slice(0, MAX_COLLAPSED) }
}

/** Type guard for layout directions. */
export function isDirection(value: unknown): value is LayoutDirection {
  return value === 'DOWN' || value === 'RIGHT'
}
