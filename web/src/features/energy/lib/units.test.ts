import { describe, expect, it } from 'vitest'

import { energyParts, formatEnergy, formatPower, powerParts } from './units'

describe('power', () => {
  it('keeps about three significant digits', () => {
    expect(powerParts(742, 'en')).toEqual({ value: '742', unit: 'W' })
    expect(powerParts(7.44, 'en')).toEqual({ value: '7.4', unit: 'W' })
    expect(powerParts(0, 'en')).toEqual({ value: '0', unit: 'W' })
    expect(powerParts(1240, 'en')).toEqual({ value: '1.24', unit: 'kW' })
    expect(powerParts(48_300, 'en')).toEqual({ value: '48.3', unit: 'kW' })
    expect(powerParts(512_000, 'en')).toEqual({ value: '512', unit: 'kW' })
    expect(powerParts(2_500_000, 'en')).toEqual({ value: '2.5', unit: 'MW' })
  })

  it('formats with a non-breaking space and a placeholder', () => {
    expect(formatPower(1240, 'en')).toBe('1.24 kW')
    expect(formatPower(null)).toBe('—')
    expect(formatPower(Number.NaN)).toBe('—')
    expect(powerParts(undefined)).toBeNull()
  })

  it('uses the French decimal separator', () => {
    expect(formatPower(1240, 'fr')).toBe('1,24 kW')
  })
})

describe('energy', () => {
  it('keeps the Wh resolution under 1 kWh', () => {
    expect(energyParts(0.412, 'en')).toEqual({ value: '0.412', unit: 'kWh' })
    expect(energyParts(5.274, 'en')).toEqual({ value: '5.27', unit: 'kWh' })
    expect(energyParts(31.26, 'en')).toEqual({ value: '31.3', unit: 'kWh' })
    expect(energyParts(312.4, 'en')).toEqual({ value: '312', unit: 'kWh' })
    expect(energyParts(0, 'en')).toEqual({ value: '0', unit: 'kWh' })
  })

  it('scales to MWh and GWh', () => {
    expect(energyParts(1250, 'en')).toEqual({ value: '1.25', unit: 'MWh' })
    expect(energyParts(3_400_000, 'en')).toEqual({ value: '3.4', unit: 'GWh' })
    expect(formatEnergy(1250, 'en')).toBe('1.25 MWh')
    expect(formatEnergy(undefined)).toBe('—')
  })
})
