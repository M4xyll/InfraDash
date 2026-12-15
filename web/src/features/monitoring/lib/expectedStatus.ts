/**
 * HTTP monitors accept a list of status codes and ranges, e.g. "200",
 * "200-299" or "200,204,301-302" (server default "200-399"). These helpers
 * validate the syntax as the user types and describe what it accepts.
 */

/** Inclusive range of HTTP status codes. */
export interface StatusCodeRange {
  from: number
  to: number
}

export type ExpectedStatusError = 'empty' | 'tooLong' | 'syntax' | 'outOfRange' | 'reversed'

export type ExpectedStatusParse =
  { ok: true; ranges: StatusCodeRange[] } | { ok: false; error: ExpectedStatusError; token: string }

/** Default of the server (monitors.expected_status). */
export const DEFAULT_EXPECTED_STATUS = '200-399'

/** Examples offered by the syntax help. */
export const EXPECTED_STATUS_EXAMPLES = ['200', '200-299', '200-399', '200,204,301-302'] as const

const MIN_CODE = 100
const MAX_CODE = 599
/** Server limits (expected_status.go): length of the spec and number of items. */
export const MAX_EXPECTED_STATUS_LENGTH = 128
export const MAX_EXPECTED_STATUS_ITEMS = 32
const TOKEN_RE = /^(\d{3})(?:\s*-\s*(\d{3}))?$/

/** Parses a spec into sorted, merged ranges, or reports the first bad token. */
export function parseExpectedStatus(spec: string): ExpectedStatusParse {
  const trimmed = spec.trim()
  if (!trimmed) return { ok: false, error: 'empty', token: '' }
  const tokens = trimmed.split(',')
  if (trimmed.length > MAX_EXPECTED_STATUS_LENGTH || tokens.length > MAX_EXPECTED_STATUS_ITEMS) {
    return { ok: false, error: 'tooLong', token: '' }
  }
  const ranges: StatusCodeRange[] = []
  for (const raw of tokens) {
    const token = raw.trim()
    const match = TOKEN_RE.exec(token)
    if (!match) return { ok: false, error: 'syntax', token }
    const from = Number(match[1])
    const to = match[2] === undefined ? from : Number(match[2])
    if (from < MIN_CODE || from > MAX_CODE || to < MIN_CODE || to > MAX_CODE) {
      return { ok: false, error: 'outOfRange', token }
    }
    if (from > to) return { ok: false, error: 'reversed', token }
    ranges.push({ from, to })
  }
  return { ok: true, ranges: mergeRanges(ranges) }
}

/** Sorts ranges and merges overlapping or adjacent ones. */
export function mergeRanges(ranges: readonly StatusCodeRange[]): StatusCodeRange[] {
  const sorted = [...ranges].sort((a, b) => a.from - b.from || a.to - b.to)
  const merged: StatusCodeRange[] = []
  for (const range of sorted) {
    const last = merged[merged.length - 1]
    if (last && range.from <= last.to + 1) last.to = Math.max(last.to, range.to)
    else merged.push({ ...range })
  }
  return merged
}

/** True when `code` is accepted by the parsed ranges. */
export function matchesExpectedStatus(code: number, ranges: readonly StatusCodeRange[]): boolean {
  return ranges.some((r) => code >= r.from && code <= r.to)
}

/** Number of distinct codes accepted. */
export function countAcceptedCodes(ranges: readonly StatusCodeRange[]): number {
  return ranges.reduce((sum, r) => sum + (r.to - r.from + 1), 0)
}

/** "200–299" (en dash) or "204". */
export function formatRange(range: StatusCodeRange): string {
  return range.from === range.to ? String(range.from) : `${range.from}–${range.to}`
}

/** Canonical form sent to the server: tokens trimmed, no inner spaces. */
export function normalizeExpectedStatus(spec: string): string {
  return spec
    .split(',')
    .map((token) => token.trim().replace(/\s*-\s*/, '-'))
    .join(',')
}
