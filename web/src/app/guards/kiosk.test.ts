import { afterEach, describe, expect, it } from 'vitest'

import { getAuthMode, setBearerToken } from '@/api/session'

import { kioskLoader, leaveKioskMode, parseKioskHash, readKioskToken } from './kiosk'

const TOKEN = `idt_${'a1B2c3D4e5'.repeat(4)}`

afterEach(() => {
  setBearerToken(null)
  window.sessionStorage.clear()
  window.history.replaceState(null, '', '/')
})

describe('parseKioskHash', () => {
  it('reads a valid token', () => {
    expect(parseKioskHash(`#token=${TOKEN}`)).toBe(TOKEN)
    expect(parseKioskHash(`#view=wall&token=${TOKEN}`)).toBe(TOKEN)
  })

  it.each([
    '',
    '#',
    '#token=',
    '#token=idt_short',
    `#token=${TOKEN}x`,
    `#token=abc_${'a'.repeat(40)}`,
  ])('rejects %j', (hash) => {
    expect(parseKioskHash(hash)).toBeNull()
  })
})

describe('kioskLoader', () => {
  it('stores the token from the fragment and switches to bearer mode', () => {
    window.history.replaceState(null, '', `/tv#token=${TOKEN}`)
    kioskLoader()
    expect(readKioskToken()).toBe(TOKEN)
    expect(getAuthMode()).toEqual({ kind: 'bearer', token: TOKEN })
  })

  it('keeps session mode without a token', () => {
    window.history.replaceState(null, '', '/tv')
    kioskLoader()
    expect(getAuthMode()).toEqual({ kind: 'session' })
  })

  it('leaves bearer mode outside /tv', () => {
    setBearerToken(TOKEN)
    leaveKioskMode('/tv')
    expect(getAuthMode().kind).toBe('bearer')
    leaveKioskMode('/servers')
    expect(getAuthMode().kind).toBe('session')
  })
})
