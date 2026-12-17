import { describe, expect, it } from 'vitest'

import { isFeatureEnabled } from './features'

describe('isFeatureEnabled', () => {
  it('uses the server defaults while settings are unknown', () => {
    expect(isFeatureEnabled(undefined, 'backups')).toBe(true)
    expect(isFeatureEnabled(undefined, 'ddos')).toBe(true)
    expect(isFeatureEnabled(null, 'energy')).toBe(false)
  })

  it('follows the settings once loaded', () => {
    const settings = {
      'features.backups': false,
      'features.ddos': true,
      'features.energy': true,
    }
    expect(isFeatureEnabled(settings, 'backups')).toBe(false)
    expect(isFeatureEnabled(settings, 'ddos')).toBe(true)
    expect(isFeatureEnabled(settings, 'energy')).toBe(true)
  })
})
