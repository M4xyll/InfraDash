import { describe, expect, it } from 'vitest'

import {
  frameShift,
  mergePositions,
  positionsFromRecord,
  positionsToRecord,
  snapPosition,
} from './layoutMerge'

const parentOf = new Map<string, string | null>([
  ['internet', null],
  ['server:a', null],
  ['vm:a1', 'server:a'],
  ['container:c1', 'vm:a1'],
  ['server:new', null],
])

describe('mergePositions', () => {
  it('never moves known (saved or dragged) nodes', () => {
    const known = new Map([['server:a', { x: 900, y: 40 }]])
    const computed = new Map([['server:a', { x: 0, y: 100 }]])
    const out = mergePositions({ ids: ['server:a'], parentOf, known, computed })
    expect(out.get('server:a')).toEqual({ x: 900, y: 40 })
  })

  it('anchors a new node to its nearest positioned ancestor with the ELK offset', () => {
    // The user dragged server:a far from where ELK would put it.
    const known = new Map([['server:a', { x: 1000, y: 500 }]])
    const computed = new Map([
      ['server:a', { x: 100, y: 100 }],
      ['vm:a1', { x: 80, y: 260 }],
      ['container:c1', { x: 90, y: 360 }],
    ])
    const out = mergePositions({
      ids: ['server:a', 'vm:a1', 'container:c1'],
      parentOf,
      known,
      computed,
    })
    expect(out.get('vm:a1')).toEqual({ x: 980, y: 660 })
    // Skips the unpositioned vm and anchors on the server.
    expect(out.get('container:c1')).toEqual({ x: 990, y: 760 })
  })

  it('shifts orphans by the median offset between the two frames', () => {
    const known = new Map([
      ['internet', { x: 210, y: 10 }],
      ['server:a', { x: 110, y: 210 }],
    ])
    const computed = new Map([
      ['internet', { x: 200, y: 0 }],
      ['server:a', { x: 100, y: 200 }],
      ['server:new', { x: 400, y: 200 }],
    ])
    const out = mergePositions({
      ids: ['internet', 'server:a', 'server:new'],
      parentOf,
      known,
      computed,
    })
    expect(out.get('server:new')).toEqual({ x: 410, y: 210 })
  })

  it('uses plain ELK positions when nothing is known (automatic layout)', () => {
    const computed = new Map([
      ['server:a', { x: 5, y: 6 }],
      ['vm:a1', { x: 7, y: 8 }],
    ])
    const out = mergePositions({ ids: ['server:a', 'vm:a1'], parentOf, known: new Map(), computed })
    expect(out).toEqual(computed)
  })

  it('skips ids that neither side can place', () => {
    const out = mergePositions({ ids: ['ghost'], parentOf, known: new Map(), computed: new Map() })
    expect(out.size).toBe(0)
  })
})

describe('frameShift', () => {
  it('is robust to a single outlier (median)', () => {
    const known = new Map([
      ['a', { x: 10, y: 0 }],
      ['b', { x: 10, y: 0 }],
      ['c', { x: 5000, y: 0 }],
    ])
    const computed = new Map([
      ['a', { x: 0, y: 0 }],
      ['b', { x: 0, y: 0 }],
      ['c', { x: 0, y: 0 }],
    ])
    expect(frameShift(known, computed)).toEqual({ x: 10, y: 0 })
    expect(frameShift(new Map(), computed)).toEqual({ x: 0, y: 0 })
  })
})

describe('snapPosition', () => {
  it('rounds, or snaps to the grid', () => {
    expect(snapPosition({ x: 10.4, y: 10.6 }, null)).toEqual({ x: 10, y: 11 })
    expect(snapPosition({ x: 37, y: 11 }, 24)).toEqual({ x: 48, y: 0 })
  })
})

describe('saved positions', () => {
  it('reads valid entries only', () => {
    const record = {
      a: { x: 1, y: 2 },
      b: { x: Number.NaN, y: 0 },
      c: null as unknown as { x: number; y: number },
    }
    expect([...positionsFromRecord(record)]).toEqual([['a', { x: 1, y: 2 }]])
  })

  it('writes rounded positions, visible nodes first, within the limit', () => {
    const positions = new Map([
      ['hidden', { x: 1.2, y: 1.7 }],
      ['visible', { x: 3.5, y: 4.4 }],
    ])
    expect(positionsToRecord(positions, ['visible'], 1)).toEqual({ visible: { x: 4, y: 4 } })
    expect(positionsToRecord(positions, ['visible'], 10)).toEqual({
      visible: { x: 4, y: 4 },
      hidden: { x: 1, y: 2 },
    })
  })
})
