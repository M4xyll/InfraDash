import { describe, expect, it } from 'vitest'

import { prettyJson, tokenizeJson } from './jsonTokens'

describe('tokenizeJson', () => {
  it('classifies keys and values', () => {
    const json = prettyJson({ name: 'ci', count: -2.5, ok: true, gone: null })
    const kinds = tokenizeJson(json)
      .filter((t) => t.kind !== 'punct')
      .map((t) => `${t.kind}:${t.text}`)
    expect(kinds).toEqual([
      'key:"name"',
      'string:"ci"',
      'key:"count"',
      'number:-2.5',
      'key:"ok"',
      'boolean:true',
      'key:"gone"',
      'null:null',
    ])
  })

  it('keeps every character', () => {
    const json = prettyJson({ a: ['x "quoted"', 1e21, { b: false }], c: 'true' })
    expect(
      tokenizeJson(json)
        .map((t) => t.text)
        .join(''),
    ).toBe(json)
  })

  it('treats strings that look like literals as strings', () => {
    const tokens = tokenizeJson(prettyJson({ c: 'null' }))
    expect(tokens.find((t) => t.text === '"null"')?.kind).toBe('string')
  })
})

describe('prettyJson', () => {
  it('handles missing and cyclic values', () => {
    expect(prettyJson(undefined)).toBe('{}')
    const cyclic: Record<string, unknown> = {}
    cyclic.self = cyclic
    expect(prettyJson(cyclic)).toBe('{}')
  })
})
