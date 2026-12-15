/** A detail value made printable. */
export interface DetailValue {
  text: string
  /** Structured or technical values read better in monospace. */
  mono: boolean
}

const MAX_TEXT = 500

/**
 * Turns the free-form `details` of a test result into label/value pairs:
 * keys are humanised ("nodes_found" → "Nodes found"), objects become
 * compact JSON, long values are truncated.
 */
export function detailEntries(
  details: Record<string, unknown> | null | undefined,
): [string, DetailValue][] {
  if (!details) return []
  return Object.entries(details).map(([key, value]) => [humanizeKey(key), toDetailValue(value)])
}

/** "nodes_found" → "Nodes found". */
export function humanizeKey(key: string): string {
  const words = key.replace(/[_-]+/g, ' ').trim()
  return words ? words.charAt(0).toUpperCase() + words.slice(1) : key
}

function toDetailValue(value: unknown): DetailValue {
  if (value === null || value === undefined) return { text: '', mono: false }
  if (typeof value === 'string') return { text: truncate(value), mono: false }
  if (typeof value === 'number' || typeof value === 'boolean')
    return { text: String(value), mono: true }
  if (Array.isArray(value) && value.every((v) => typeof v === 'string' || typeof v === 'number'))
    return { text: truncate(value.join(', ')), mono: true }
  return { text: truncate(JSON.stringify(value)), mono: true }
}

function truncate(text: string): string {
  return text.length > MAX_TEXT ? `${text.slice(0, MAX_TEXT)}…` : text
}
