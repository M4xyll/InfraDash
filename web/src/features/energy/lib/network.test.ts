import { describe, expect, it } from 'vitest'

import { bmcUrlError, isHost, isSha256Fingerprint, normalizeBmcUrl, normalizeHost } from './network'

describe('hosts', () => {
  it('normalises like the server', () => {
    expect(normalizeHost('  BMC-01.Example.org. ')).toBe('bmc-01.example.org')
  })

  it('accepts DNS names and IP addresses', () => {
    expect(isHost('bmc-01.example.org')).toBe(true)
    expect(isHost('localhost')).toBe(true)
    expect(isHost('10.0.0.12')).toBe(true)
    expect(isHost('fd00::12')).toBe(true)
  })

  it('refuses obvious typos', () => {
    expect(isHost('')).toBe(false)
    expect(isHost('bmc..example')).toBe(false)
    expect(isHost('-bmc.example')).toBe(false)
    expect(isHost('bmc_01.example')).toBe(false)
    expect(isHost('https://bmc')).toBe(false)
    expect(isHost(`${'a'.repeat(64)}.example`)).toBe(false)
  })
})

describe('BMC URLs', () => {
  it('trims trailing slashes like the server', () => {
    expect(normalizeBmcUrl(' https://bmc.example// ')).toBe('https://bmc.example')
  })

  it('accepts https://host[:port]', () => {
    expect(bmcUrlError('https://bmc.example')).toBeNull()
    expect(bmcUrlError('https://10.0.0.12:8443/')).toBeNull()
    expect(bmcUrlError('https://[fd00::12]')).toBeNull()
  })

  it('refuses anything that would send the password elsewhere', () => {
    expect(bmcUrlError('')).toBe('common:validation.required')
    expect(bmcUrlError('bmc.example')).toBe('energy:validation.httpsUrl')
    expect(bmcUrlError('http://bmc.example')).toBe('energy:validation.httpsUrl')
    expect(bmcUrlError('https://bmc.example/redfish/v1')).toBe('energy:validation.urlExtra')
    expect(bmcUrlError('https://root:pw@bmc.example')).toBe('energy:validation.urlExtra')
    expect(bmcUrlError('https://bmc.example?x=1')).toBe('energy:validation.urlExtra')
  })
})

describe('isSha256Fingerprint', () => {
  const hex = 'ab'.repeat(32)
  it('accepts 64 hex digits with or without colons', () => {
    expect(isSha256Fingerprint(hex)).toBe(true)
    expect(isSha256Fingerprint(hex.toUpperCase().match(/../g)?.join(':') ?? '')).toBe(true)
    expect(isSha256Fingerprint(` ${hex} `)).toBe(true)
  })

  it('refuses other digests and separators the server does not strip', () => {
    expect(isSha256Fingerprint('ab'.repeat(20))).toBe(false)
    expect(isSha256Fingerprint(`${'ab'.repeat(31)}zz`)).toBe(false)
    expect(isSha256Fingerprint(hex.match(/../g)?.join(' ') ?? '')).toBe(false)
  })
})
