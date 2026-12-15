export interface BackoffOptions {
  /** First retry delay (ms). */
  baseMs: number
  /** Upper bound before jitter (ms). */
  maxMs: number
}

export const DEFAULT_BACKOFF: BackoffOptions = { baseMs: 1_000, maxMs: 30_000 }

/**
 * Exponential backoff with "equal jitter": the delay for `attempt` (0-based)
 * is uniformly drawn in [cap/2, cap] where cap = min(max, base·2^attempt).
 * Half the window stays deterministic (no thundering herd of instant
 * retries), half is random (clients spread out after a server restart).
 */
export function computeBackoff(
  attempt: number,
  options: BackoffOptions = DEFAULT_BACKOFF,
  random: () => number = Math.random,
): number {
  const exp = Math.min(options.maxMs, options.baseMs * 2 ** Math.max(0, Math.min(attempt, 30)))
  const half = exp / 2
  return Math.round(half + random() * half)
}
