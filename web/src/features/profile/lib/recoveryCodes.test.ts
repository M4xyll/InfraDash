import { afterEach, describe, expect, it, vi } from 'vitest'

import { downloadTextFile, recoveryCodesFilename, recoveryCodesText } from './recoveryCodes'

const codes = ['abcd-efgh-23', 'ijkl-mnop-45']

describe('recoveryCodesText', () => {
  const text = recoveryCodesText(codes, {
    instanceName: 'Homelab',
    username: 'ada',
    origin: 'https://dash.example.com',
    generatedAt: new Date('2026-12-15T12:00:00Z'),
  })

  it('lists every code on its own line', () => {
    const lines = text.split('\r\n')
    for (const code of codes) expect(lines).toContain(code)
  })

  it('says where the codes belong', () => {
    expect(text).toContain('Homelab')
    expect(text).toContain('Account: ada')
    expect(text).toContain('https://dash.example.com')
    expect(text).toContain('2026-12-15T12:00:00.000Z')
  })

  it('uses CRLF line endings', () => {
    expect(text).not.toMatch(/[^\r]\n/)
  })
})

describe('recoveryCodesFilename', () => {
  it('slugifies the instance name', () => {
    expect(recoveryCodesFilename('Ops Lab #2')).toBe('infradash-ops-lab-2-recovery-codes.txt')
    expect(recoveryCodesFilename('Données Été')).toBe('infradash-donnees-ete-recovery-codes.txt')
  })
  it('falls back to a generic name', () => {
    expect(recoveryCodesFilename('InfraDash')).toBe('infradash-recovery-codes.txt')
    expect(recoveryCodesFilename('***')).toBe('infradash-recovery-codes.txt')
  })
})

describe('downloadTextFile', () => {
  afterEach(() => vi.restoreAllMocks())

  it('clicks a temporary link to an object URL', () => {
    const create = vi.fn(() => 'blob:test')
    const revoke = vi.fn()
    Object.assign(URL, { createObjectURL: create, revokeObjectURL: revoke })
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => undefined)
    vi.useFakeTimers()
    downloadTextFile('codes.txt', 'abc')
    expect(create).toHaveBeenCalledOnce()
    expect(click).toHaveBeenCalledOnce()
    expect(document.querySelector('a[download]')).toBeNull()
    vi.runAllTimers()
    expect(revoke).toHaveBeenCalledWith('blob:test')
    vi.useRealTimers()
  })
})
