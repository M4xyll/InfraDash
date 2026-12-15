import { describe, expect, it } from 'vitest'

import { parseId, parseMonitorStatus, parseMonitorType } from './filters'

describe('URL filter parsing', () => {
  it('keeps known statuses and types only', () => {
    expect(parseMonitorStatus('down')).toBe('down')
    expect(parseMonitorStatus('degraded')).toBeNull()
    expect(parseMonitorStatus(undefined)).toBeNull()
    expect(parseMonitorType('tcp')).toBe('tcp')
    expect(parseMonitorType('udp')).toBeNull()
  })

  it('accepts UUIDs only as ids', () => {
    expect(parseId('6f1c2a7e-3b4d-4c5e-9f60-718293a4b5c6')).toBe(
      '6f1c2a7e-3b4d-4c5e-9f60-718293a4b5c6',
    )
    expect(parseId('../../etc')).toBeNull()
    expect(parseId(null)).toBeNull()
  })
})
