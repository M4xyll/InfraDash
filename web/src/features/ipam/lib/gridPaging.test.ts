import { describe, expect, it } from 'vitest'

import { parseCidr, type CidrInfo } from './cidr'
import {
  clampPage,
  gridColumns,
  gridPageCount,
  indexInPage,
  moveIndex,
  pageForAddress,
  pageOffset,
  pageRange,
  pageSlotCount,
} from './gridPaging'

const cidr = (text: string): CidrInfo => {
  const info = parseCidr(text)
  if (!info) throw new Error(`invalid ${text}`)
  return info
}

describe('gridPageCount', () => {
  it('fits small subnets on one page', () => {
    expect(gridPageCount(16n)).toBe(1)
    expect(gridPageCount(256n)).toBe(1)
    expect(gridPageCount(1n)).toBe(1)
    expect(gridPageCount(0n)).toBe(1)
  })

  it('splits larger subnets into /24 pages', () => {
    expect(gridPageCount(cidr('10.0.0.0/23').size)).toBe(2)
    expect(gridPageCount(cidr('10.0.0.0/16').size)).toBe(256)
    expect(gridPageCount(cidr('10.0.0.0/8').size)).toBe(65536)
    expect(gridPageCount(257n)).toBe(2)
  })
})

describe('page helpers', () => {
  it('clamps pages', () => {
    expect(clampPage(-3, 4)).toBe(0)
    expect(clampPage(9, 4)).toBe(3)
    expect(clampPage(Number.NaN, 4)).toBe(0)
    expect(clampPage(1.7, 4)).toBe(1)
  })

  it('computes offsets and slot counts', () => {
    expect(pageOffset(3)).toBe(768)
    expect(pageSlotCount(16n, 0)).toBe(16)
    expect(pageSlotCount(512n, 1)).toBe(256)
    expect(pageSlotCount(300n, 1)).toBe(44)
    expect(pageSlotCount(256n, 1)).toBe(0)
  })

  it('labels pages with their range and /24', () => {
    const info = cidr('10.20.0.0/22')
    expect(pageRange(info, 0)).toEqual({
      first: '10.20.0.0',
      last: '10.20.0.255',
      cidr: '10.20.0.0/24',
    })
    expect(pageRange(info, 3)).toEqual({
      first: '10.20.3.0',
      last: '10.20.3.255',
      cidr: '10.20.3.0/24',
    })
    expect(pageRange(cidr('192.168.1.64/28'), 0)).toEqual({
      first: '192.168.1.64',
      last: '192.168.1.79',
      cidr: null,
    })
  })

  it('finds the page and cell of an address', () => {
    const info = cidr('10.0.0.0/16')
    expect(pageForAddress(info, '10.0.3.7')).toBe(3)
    expect(indexInPage(info, '10.0.3.7')).toBe(7)
    expect(pageForAddress(info, '10.1.0.0')).toBeNull()
    expect(pageForAddress(info, '::1')).toBeNull()
    expect(indexInPage(info, 'nope')).toBeNull()
    expect(indexInPage(cidr('10.0.0.32/27'), '10.0.0.40')).toBe(8)
  })

  it('picks the column count', () => {
    expect(gridColumns(256)).toBe(16)
    expect(gridColumns(16)).toBe(16)
    expect(gridColumns(4)).toBe(4)
    expect(gridColumns(0)).toBe(1)
  })
})

describe('moveIndex', () => {
  const grid = { count: 256, columns: 16 }

  it('moves with arrows and stops at the edges', () => {
    expect(moveIndex(17, 'ArrowRight', grid)).toBe(18)
    expect(moveIndex(17, 'ArrowLeft', grid)).toBe(16)
    expect(moveIndex(17, 'ArrowUp', grid)).toBe(1)
    expect(moveIndex(17, 'ArrowDown', grid)).toBe(33)
    expect(moveIndex(0, 'ArrowLeft', grid)).toBe(0)
    expect(moveIndex(3, 'ArrowUp', grid)).toBe(3)
    expect(moveIndex(255, 'ArrowRight', grid)).toBe(255)
    expect(moveIndex(250, 'ArrowDown', grid)).toBe(250)
  })

  it('wraps left/right across rows like reading order', () => {
    expect(moveIndex(15, 'ArrowRight', grid)).toBe(16)
    expect(moveIndex(16, 'ArrowLeft', grid)).toBe(15)
  })

  it('handles Home/End within the row and with ctrl', () => {
    expect(moveIndex(37, 'Home', grid)).toBe(32)
    expect(moveIndex(37, 'End', grid)).toBe(47)
    expect(moveIndex(37, 'Home', { ...grid, ctrl: true })).toBe(0)
    expect(moveIndex(37, 'End', { ...grid, ctrl: true })).toBe(255)
  })

  it('jumps to the first/last row with PageUp/PageDown', () => {
    expect(moveIndex(37, 'PageUp', grid)).toBe(5)
    expect(moveIndex(37, 'PageDown', grid)).toBe(245)
  })

  it('copes with a short last row', () => {
    const short = { count: 20, columns: 16 }
    expect(moveIndex(5, 'ArrowDown', short)).toBe(5)
    expect(moveIndex(3, 'PageDown', short)).toBe(19)
    expect(moveIndex(17, 'End', short)).toBe(19)
    expect(moveIndex(99, 'ArrowLeft', short)).toBe(18)
  })
})
