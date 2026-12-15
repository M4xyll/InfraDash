import { describe, expect, it } from 'vitest'

import { showCapacityLine } from './bandwidthChart'

describe('showCapacityLine', () => {
  it('draws the line only when the peak gets close to the capacity', () => {
    expect(showCapacityLine({ rx_max: 2.2e9, tx_max: 7.4e8 }, 10_000)).toBe(false)
    expect(showCapacityLine({ rx_max: 4.5e9, tx_max: 1e9 }, 10_000)).toBe(true)
    expect(showCapacityLine({ rx_max: 1e8, tx_max: 9.5e8 }, 1_000)).toBe(true)
  })

  it('needs stats and a positive capacity', () => {
    expect(showCapacityLine(undefined, 1_000)).toBe(false)
    expect(showCapacityLine({ rx_max: 1e9, tx_max: 1e9 }, null)).toBe(false)
    expect(showCapacityLine({ rx_max: 1e9, tx_max: 1e9 }, 0)).toBe(false)
  })
})
