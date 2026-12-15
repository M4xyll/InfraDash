import { describe, expect, it } from 'vitest'

import type { ApiToken } from '@/api/types'

import { compareTokens, expiresInDays, expiryDate, kioskAddress, tokenState } from './tokens'

const NOW = Date.parse('2026-12-15T12:00:00Z')

function token(partial: Partial<ApiToken>): ApiToken {
  return {
    id: 'id',
    name: 'ci',
    kind: 'api',
    token_prefix: 'idt_ab12',
    permissions: ['assets:read'],
    user: { id: 'u1', username: 'ada' },
    expires_at: null,
    last_used_at: null,
    last_used_ip: null,
    revoked_at: null,
    created_at: '2026-12-01T00:00:00Z',
    ...partial,
  }
}

describe('tokenState', () => {
  it('reports active tokens', () => {
    expect(tokenState(token({}), NOW)).toBe('active')
    expect(tokenState(token({ expires_at: '2027-01-01T00:00:00Z' }), NOW)).toBe('active')
  })
  it('reports expired tokens', () => {
    expect(tokenState(token({ expires_at: '2026-12-15T11:59:59Z' }), NOW)).toBe('expired')
  })
  it('prefers revoked over expired', () => {
    expect(
      tokenState(
        token({ expires_at: '2026-01-01T00:00:00Z', revoked_at: '2025-12-01T00:00:00Z' }),
        NOW,
      ),
    ).toBe('revoked')
  })
})

describe('expiresInDays', () => {
  it('maps presets', () => {
    expect(expiresInDays('30', null)).toBe(30)
    expect(expiresInDays('never', 12)).toBeNull()
    expect(expiresInDays('custom', 12)).toBe(12)
    expect(expiresInDays('custom', null)).toBeNull()
  })
})

describe('expiryDate', () => {
  it('adds whole days', () => {
    expect(expiryDate(1, NOW)?.toISOString()).toBe('2026-12-16T12:00:00.000Z')
    expect(expiryDate(null, NOW)).toBeNull()
    expect(expiryDate(Number.NaN, NOW)).toBeNull()
  })
})

describe('kioskAddress', () => {
  it('joins origin and path without doubling slashes', () => {
    expect(kioskAddress('https://dash.example.com/', '/tv#token=idt_x')).toBe(
      'https://dash.example.com/tv#token=idt_x',
    )
    expect(kioskAddress('http://10.0.0.2:8080', 'tv#token=idt_x')).toBe(
      'http://10.0.0.2:8080/tv#token=idt_x',
    )
  })
})

describe('compareTokens', () => {
  it('puts active tokens first, newest first', () => {
    const list = [
      token({ id: 'revoked', revoked_at: '2026-12-02T00:00:00Z' }),
      token({ id: 'old', created_at: '2026-11-01T00:00:00Z' }),
      token({ id: 'new', created_at: '2026-12-10T00:00:00Z' }),
      token({ id: 'expired', expires_at: '2026-12-01T00:00:00Z' }),
    ]
    expect(list.sort((a, b) => compareTokens(a, b, NOW)).map((t) => t.id)).toEqual([
      'new',
      'old',
      'expired',
      'revoked',
    ])
  })
})
