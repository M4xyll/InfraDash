/**
 * Share of a link capacity used by a bit rate, in percent (0..∞), or null when
 * no capacity is configured (0 means "unknown", not "zero").
 */
export function capacityPct(
  bps: number | null | undefined,
  capacityMbps: number | null | undefined,
) {
  if (typeof bps !== 'number' || !Number.isFinite(bps)) return null
  if (typeof capacityMbps !== 'number' || !Number.isFinite(capacityMbps) || capacityMbps <= 0)
    return null
  return (Math.max(0, bps) / (capacityMbps * 1_000_000)) * 100
}

/** Parses the decimal string counters of the IPAM summary (v4_size can exceed 2^53 in theory). */
export function parseCount(value: string | number | null | undefined): number | null {
  if (typeof value === 'number') return Number.isFinite(value) ? value : null
  if (typeof value !== 'string' || !/^\d+$/.test(value.trim())) return null
  const n = Number(value.trim())
  return Number.isFinite(n) ? n : null
}

/**
 * Tone of a usage figure in a headline: neutral while comfortable (status
 * colours are reserved for things that need a look), amber from `warnAt`,
 * red from `critAt`. Missing data stays neutral.
 */
export function thresholdTone(
  pct: number | null | undefined,
  warnAt: number,
  critAt = 95,
): 'neutral' | 'degraded' | 'down' {
  if (typeof pct !== 'number' || !Number.isFinite(pct)) return 'neutral'
  if (pct >= critAt) return 'down'
  if (pct >= warnAt) return 'degraded'
  return 'neutral'
}
