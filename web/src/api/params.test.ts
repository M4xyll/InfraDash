import { describe, expect, it } from 'vitest'

import { serializeParams, withParams } from './params'

describe('serializeParams', () => {
  it('skips empty values', () => {
    expect(serializeParams({ a: undefined, b: null, c: '', d: [], e: 0, f: false })).toBe(
      'e=0&f=false',
    )
  })

  it('joins arrays with commas and encodes values', () => {
    expect(serializeParams({ include: ['containers', 'backups'], q: 'a b&c' })).toBe(
      'include=containers%2Cbackups&q=a+b%26c',
    )
  })

  it('formats dates as RFC 3339', () => {
    expect(serializeParams({ from: new Date(Date.UTC(2026, 0, 2, 3, 4, 5)) })).toBe(
      'from=2026-01-02T03%3A04%3A05.000Z',
    )
  })

  it('returns an empty string without params', () => {
    expect(serializeParams(undefined)).toBe('')
  })
})

describe('withParams', () => {
  it('appends a query string only when needed', () => {
    expect(withParams('/api/v1/assets', { kind: 'vm' })).toBe('/api/v1/assets?kind=vm')
    expect(withParams('/api/v1/assets', { kind: undefined })).toBe('/api/v1/assets')
  })
})
