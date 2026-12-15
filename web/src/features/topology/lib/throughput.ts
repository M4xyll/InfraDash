/**
 * Visual encoding of an uplink's live throughput. Rates span nine orders of
 * magnitude (idle homelab to 10 Gbps), so both stroke width and dash speed
 * follow a log scale: every ×10 adds the same visual step.
 */
export interface UplinkVisual {
  /** Stroke width of the moving dashes, in px. */
  width: number
  /** Seconds for one dash cycle (shorter = faster). */
  durationSec: number
  /** No measurable traffic: draw a still, faint line. */
  idle: boolean
}

const MIN_WIDTH = 1.25
const MAX_WIDTH = 5
const SLOWEST = 3.2
const FASTEST = 0.45
/** 1 kbps … 10 Gbps mapped onto 0 … 1. */
const LOG_FLOOR = 3
const LOG_CEIL = 10

/** 0..1 position of a bit rate on the log scale. */
export function throughputLevel(bps: number): number {
  if (!Number.isFinite(bps) || bps <= 0) return 0
  const level = (Math.log10(bps) - LOG_FLOOR) / (LOG_CEIL - LOG_FLOOR)
  return Math.min(1, Math.max(0, level))
}

/** Stroke width and dash speed for an uplink carrying `rx + tx`. */
export function uplinkVisual(
  rxBps: number | null | undefined,
  txBps: number | null | undefined,
): UplinkVisual {
  const total = (rxBps ?? 0) + (txBps ?? 0)
  const level = throughputLevel(total)
  if (level === 0) return { width: MIN_WIDTH, durationSec: SLOWEST, idle: true }
  return {
    width: round(MIN_WIDTH + (MAX_WIDTH - MIN_WIDTH) * level),
    durationSec: round(SLOWEST - (SLOWEST - FASTEST) * level),
    idle: false,
  }
}

function round(value: number): number {
  return Math.round(value * 100) / 100
}
