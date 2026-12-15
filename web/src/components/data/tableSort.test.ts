import { describe, expect, it } from 'vitest'

import { compareValues, nextSort, parseSort } from './tableSort'

describe('table sorting', () => {
  it('parses and cycles sort values', () => {
    expect(parseSort('-name')).toEqual({ key: 'name', desc: true })
    expect(parseSort(undefined)).toBeNull()
    expect(nextSort(undefined, 'name')).toBe('name')
    expect(nextSort('name', 'name')).toBe('-name')
    expect(nextSort('-name', 'name')).toBe('name')
    expect(nextSort('-name', 'status')).toBe('status')
  })

  it('sorts naturally with empty values last in both directions', () => {
    const values = ['web-10', null, 'web-2', '', 'web-1']
    expect([...values].sort((a, b) => compareValues(a, b))).toEqual([
      'web-1',
      'web-2',
      'web-10',
      null,
      '',
    ])
    expect([...values].sort((a, b) => compareValues(a, b, true))).toEqual([
      'web-10',
      'web-2',
      'web-1',
      null,
      '',
    ])
  })

  it('compares numbers and booleans', () => {
    expect([10, 2, 33].sort((a, b) => compareValues(a, b))).toEqual([2, 10, 33])
    expect([true, false].sort((a, b) => compareValues(a, b))).toEqual([false, true])
  })
})
