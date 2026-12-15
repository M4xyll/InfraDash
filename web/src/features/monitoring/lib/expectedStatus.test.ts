import { describe, expect, it } from 'vitest'

import {
  countAcceptedCodes,
  formatRange,
  matchesExpectedStatus,
  mergeRanges,
  normalizeExpectedStatus,
  parseExpectedStatus,
} from './expectedStatus'

describe('parseExpectedStatus', () => {
  it('accepts single codes, ranges and lists', () => {
    expect(parseExpectedStatus('200')).toEqual({ ok: true, ranges: [{ from: 200, to: 200 }] })
    expect(parseExpectedStatus('200-299')).toEqual({ ok: true, ranges: [{ from: 200, to: 299 }] })
    expect(parseExpectedStatus(' 200 , 204, 301 - 302 ')).toEqual({
      ok: true,
      ranges: [
        { from: 200, to: 200 },
        { from: 204, to: 204 },
        { from: 301, to: 302 },
      ],
    })
  })

  it('merges overlapping and adjacent ranges', () => {
    expect(parseExpectedStatus('200-250,240-299,300')).toEqual({
      ok: true,
      ranges: [{ from: 200, to: 300 }],
    })
  })

  it('reports empty input', () => {
    expect(parseExpectedStatus('   ')).toEqual({ ok: false, error: 'empty', token: '' })
  })

  it('reports the first malformed token', () => {
    expect(parseExpectedStatus('200,abc')).toEqual({ ok: false, error: 'syntax', token: 'abc' })
    expect(parseExpectedStatus('200,')).toEqual({ ok: false, error: 'syntax', token: '' })
    expect(parseExpectedStatus('2xx')).toEqual({ ok: false, error: 'syntax', token: '2xx' })
    expect(parseExpectedStatus('20')).toEqual({ ok: false, error: 'syntax', token: '20' })
  })

  it('enforces the server limits on length and number of items', () => {
    const many = Array.from({ length: 33 }, (_, i) => String(200 + i)).join(',')
    expect(parseExpectedStatus(many)).toMatchObject({ ok: false, error: 'tooLong' })
    const max = Array.from({ length: 32 }, (_, i) => String(200 + i)).join(',')
    expect(parseExpectedStatus(max).ok).toBe(true)
    expect(parseExpectedStatus(`200,${' '.repeat(130)}204`)).toMatchObject({
      ok: false,
      error: 'tooLong',
    })
  })

  it('rejects codes outside 100..599 and reversed ranges', () => {
    expect(parseExpectedStatus('099')).toMatchObject({ ok: false, error: 'outOfRange' })
    expect(parseExpectedStatus('200-600')).toMatchObject({ ok: false, error: 'outOfRange' })
    expect(parseExpectedStatus('299-200')).toEqual({
      ok: false,
      error: 'reversed',
      token: '299-200',
    })
  })
})

describe('range helpers', () => {
  it('matches codes against ranges', () => {
    const ranges = [
      { from: 200, to: 299 },
      { from: 301, to: 301 },
    ]
    expect(matchesExpectedStatus(204, ranges)).toBe(true)
    expect(matchesExpectedStatus(301, ranges)).toBe(true)
    expect(matchesExpectedStatus(300, ranges)).toBe(false)
  })

  it('counts and formats accepted codes', () => {
    expect(countAcceptedCodes([{ from: 200, to: 399 }])).toBe(200)
    expect(formatRange({ from: 200, to: 299 })).toBe('200–299')
    expect(formatRange({ from: 204, to: 204 })).toBe('204')
  })

  it('merges unsorted ranges without mutating the input', () => {
    const input = [
      { from: 400, to: 404 },
      { from: 200, to: 204 },
      { from: 205, to: 210 },
    ]
    expect(mergeRanges(input)).toEqual([
      { from: 200, to: 210 },
      { from: 400, to: 404 },
    ])
    expect(input[0]).toEqual({ from: 400, to: 404 })
  })

  it('normalizes the spec sent to the server', () => {
    expect(normalizeExpectedStatus(' 200 , 301 - 302 ')).toBe('200,301-302')
  })
})
