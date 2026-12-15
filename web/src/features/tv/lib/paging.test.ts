import { describe, expect, it } from 'vitest'

import { pageAt, pageCount, pageItems, rowsThatFit } from './paging'

describe('pageCount', () => {
  it('rounds up and never returns zero', () => {
    expect(pageCount(0, 5)).toBe(1)
    expect(pageCount(5, 5)).toBe(1)
    expect(pageCount(6, 5)).toBe(2)
    expect(pageCount(11, 0)).toBe(11)
  })
})

describe('pageAt', () => {
  it('wraps the rotation tick', () => {
    expect(pageAt(0, 3)).toBe(0)
    expect(pageAt(4, 3)).toBe(1)
    expect(pageAt(-1, 3)).toBe(2)
    expect(pageAt(7, 0)).toBe(0)
  })
})

describe('pageItems', () => {
  const items = ['a', 'b', 'c', 'd', 'e']
  it('slices pages and wraps out-of-range pages', () => {
    expect(pageItems(items, 0, 2)).toEqual(['a', 'b'])
    expect(pageItems(items, 2, 2)).toEqual(['e'])
    expect(pageItems(items, 3, 2)).toEqual(['a', 'b'])
  })

  it('keeps showing the list when it shrinks under the current page', () => {
    expect(pageItems(['a'], 4, 2)).toEqual(['a'])
    expect(pageItems([], 1, 2)).toEqual([])
  })
})

describe('rowsThatFit', () => {
  it('accounts for the gaps between rows', () => {
    expect(rowsThatFit(500, 80, 20)).toBe(5)
    expect(rowsThatFit(479, 80, 20)).toBe(4)
  })

  it('shows at least the minimum', () => {
    expect(rowsThatFit(0, 80, 20)).toBe(1)
    expect(rowsThatFit(10, 80, 20, 2)).toBe(2)
    expect(rowsThatFit(300, 0, 20)).toBe(1)
  })
})
