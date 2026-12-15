import { describe, expect, it } from 'vitest'

import { loginPath, safeNext } from './nextParam'

describe('safeNext', () => {
  it('accepts same-origin paths', () => {
    expect(safeNext('/servers?status=down')).toBe('/servers?status=down')
    expect(safeNext('/')).toBe('/')
  })

  it.each([
    null,
    '',
    'https://evil.test',
    '//evil.test/x',
    '/\\evil.test',
    'javascript:alert(1)',
    '/servers\nfoo',
    '/login',
    '/login/2fa',
    '/setup?x=1',
  ])('rejects %j', (value) => {
    expect(safeNext(value)).toBeNull()
  })
})

describe('loginPath', () => {
  it('adds an encoded next parameter', () => {
    expect(loginPath('/ipam/subnets/1?x=2')).toBe('/login?next=%2Fipam%2Fsubnets%2F1%3Fx%3D2')
  })

  it('omits the root and invalid destinations', () => {
    expect(loginPath('/')).toBe('/login')
    expect(loginPath('//evil')).toBe('/login')
    expect(loginPath('/servers', '/login/2fa')).toBe('/login/2fa?next=%2Fservers')
  })
})
