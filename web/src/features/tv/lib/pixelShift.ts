/**
 * Burn-in protection: the whole TV layout visits the points of a small orbit
 * in turn, so static edges never sit on the same pixels for hours. The orbit
 * is centred on the origin, so the layout never drifts away.
 */
const ORBIT: readonly (readonly [number, number])[] = [
  [0, 0],
  [1, 0],
  [1, 1],
  [0, 1],
  [-1, 1],
  [-1, 0],
  [-1, -1],
  [0, -1],
  [1, -1],
]

/** Offset (in pixels) for the n-th shift step. */
export function pixelShift(step: number, amplitude: number): { x: number; y: number } {
  const n = ORBIT.length
  const index = ((Math.floor(step) % n) + n) % n
  const [dx, dy] = ORBIT[index] ?? [0, 0]
  // `+ 0` normalises -0 so callers and tests see a plain zero.
  return { x: dx * amplitude + 0, y: dy * amplitude + 0 }
}

/** Length of a full orbit, in steps. */
export const PIXEL_SHIFT_STEPS = ORBIT.length
