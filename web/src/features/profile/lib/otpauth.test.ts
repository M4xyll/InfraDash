import { describe, expect, it } from 'vitest'

import { groupSecret, parseOtpAuth } from './otpauth'

describe('parseOtpAuth', () => {
  it('reads issuer and account', () => {
    expect(
      parseOtpAuth('otpauth://totp/InfraDash:ada%40example.com?secret=JBSWY3DP&issuer=InfraDash'),
    ).toEqual({ issuer: 'InfraDash', account: 'ada@example.com' })
  })
  it('falls back to the label issuer', () => {
    expect(parseOtpAuth('otpauth://totp/Lab:ada?secret=X')).toEqual({
      issuer: 'Lab',
      account: 'ada',
    })
  })
  it('rejects other URIs', () => {
    expect(parseOtpAuth('https://example.com')).toEqual({ issuer: null, account: null })
    expect(parseOtpAuth('nonsense')).toEqual({ issuer: null, account: null })
  })
})

describe('groupSecret', () => {
  it('groups by four', () => {
    expect(groupSecret('jbswy3dpehpk3pxp')).toBe('JBSW Y3DP EHPK 3PXP')
    expect(groupSecret('ABCDEF')).toBe('ABCD EF')
    expect(groupSecret('')).toBe('')
  })
})
