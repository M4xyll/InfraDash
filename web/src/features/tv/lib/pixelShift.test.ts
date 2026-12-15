import { describe, expect, it } from 'vitest'

import { PIXEL_SHIFT_STEPS, pixelShift } from './pixelShift'

describe('pixelShift', () => {
  it('starts at the origin and stays within the amplitude', () => {
    expect(pixelShift(0, 4)).toEqual({ x: 0, y: 0 })
    for (let step = 0; step < PIXEL_SHIFT_STEPS * 2; step++) {
      const { x, y } = pixelShift(step, 4)
      expect(Math.abs(x)).toBeLessThanOrEqual(4)
      expect(Math.abs(y)).toBeLessThanOrEqual(4)
    }
  })

  it('cycles and never drifts on average', () => {
    expect(pixelShift(PIXEL_SHIFT_STEPS + 2, 3)).toEqual(pixelShift(2, 3))
    expect(pixelShift(-1, 3)).toEqual(pixelShift(PIXEL_SHIFT_STEPS - 1, 3))
    let sx = 0
    let sy = 0
    for (let step = 0; step < PIXEL_SHIFT_STEPS; step++) {
      sx += pixelShift(step, 5).x
      sy += pixelShift(step, 5).y
    }
    expect(sx).toBe(0)
    expect(sy).toBe(0)
  })
})
