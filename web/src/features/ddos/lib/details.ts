/**
 * Provider-specific `details` of a DDoS event, pretty-printed for the
 * detail sheet. Keys are sorted so two events read the same way; values that
 * JSON cannot represent (bigint) are shown as strings instead of throwing.
 */
export function formatDetails(details: Record<string, unknown> | null | undefined): string | null {
  if (!details || typeof details !== 'object' || Object.keys(details).length === 0) return null
  return JSON.stringify(
    sortKeys(details),
    (_key, value: unknown) => (typeof value === 'bigint' ? value.toString() : value),
    2,
  )
}

function sortKeys(value: unknown): unknown {
  if (Array.isArray(value)) return value.map(sortKeys)
  if (value && typeof value === 'object') {
    return Object.fromEntries(
      Object.keys(value)
        .sort()
        .map((k) => [k, sortKeys((value as Record<string, unknown>)[k])]),
    )
  }
  return value
}

/** Duration of an event in seconds, ticking for ongoing attacks. */
export function eventDurationSeconds(
  event: { status: string; started_at: string; ended_at: string | null; duration_seconds: number },
  now: number,
): number {
  if (event.status !== 'active') return event.duration_seconds
  const started = Date.parse(event.started_at)
  if (!Number.isFinite(started)) return event.duration_seconds
  return Math.max(event.duration_seconds, Math.floor((now - started) / 1000))
}
