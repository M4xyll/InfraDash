import { describe, expect, it } from 'vitest'

import { QR_QUIET_ZONE, qrShape } from './qr'

describe('qrShape', () => {
  it('produces a valid symbol size', () => {
    const { size } = qrShape('https://dash.example.com/tv#token=idt_abc')
    expect(size).toBeGreaterThanOrEqual(21)
    expect((size - 17) % 4).toBe(0)
  })

  it('starts with the top-left finder pattern after the quiet zone', () => {
    const { path } = qrShape('hello')
    // The finder pattern's first row is 7 dark modules.
    expect(path.startsWith(`M${QR_QUIET_ZONE} ${QR_QUIET_ZONE}h7v1h-7z`)).toBe(true)
  })

  it('is deterministic', () => {
    expect(qrShape('otpauth://totp/x')).toEqual(qrShape('otpauth://totp/x'))
  })
})
