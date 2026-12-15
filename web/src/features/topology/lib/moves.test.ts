import { NodeChangeset } from '@xyflow/react'
import { describe, expect, it } from 'vitest'

import { sampleGraph } from '../test/fixtures'
import { buildModel } from './model'
import { applyMoves, settledMoves } from './moves'
import type { TopoFlowNode } from './types'

const model = buildModel(sampleGraph())

describe('settledMoves', () => {
  it('keeps final positions only (drag end, arrow keys), not drag frames', () => {
    const changes = new NodeChangeset<TopoFlowNode>([
      { id: 'a', type: 'position', position: { x: 1, y: 1 }, dragging: true },
      { id: 'b', type: 'position', position: { x: 2, y: 2 }, dragging: false },
      { id: 'c', type: 'select', selected: true },
      { id: 'd', type: 'position', dragging: false },
    ])
    expect([...settledMoves(changes)]).toEqual([['b', { x: 2, y: 2 }]])
  })
})

describe('applyMoves', () => {
  const positions = new Map([
    ['server:a', { x: 0, y: 0 }],
    ['vm:a1', { x: 0, y: 100 }],
    ['container:c1', { x: 0, y: 200 }],
    ['vm:a2', { x: 100, y: 100 }],
  ])

  it('returns null when nothing moved', () => {
    expect(
      applyMoves(model, new Set(), positions, new Map([['vm:a1', { x: 0, y: 100 }]])),
    ).toBeNull()
  })

  it('moves only the given nodes of an expanded tree', () => {
    const next = applyMoves(model, new Set(), positions, new Map([['server:a', { x: 50, y: 0 }]]))
    expect(next?.get('server:a')).toEqual({ x: 50, y: 0 })
    expect(next?.get('vm:a1')).toEqual({ x: 0, y: 100 })
    // The input is never mutated.
    expect(positions.get('server:a')).toEqual({ x: 0, y: 0 })
  })

  it('carries the hidden subtree of a collapsed node along', () => {
    const next = applyMoves(
      model,
      new Set(['server:a']),
      positions,
      new Map([['server:a', { x: 50, y: -20 }]]),
    )
    expect(next?.get('vm:a1')).toEqual({ x: 50, y: 80 })
    expect(next?.get('container:c1')).toEqual({ x: 50, y: 180 })
    expect(next?.get('vm:a2')).toEqual({ x: 150, y: 80 })
  })

  it('places a node that had no position yet', () => {
    const next = applyMoves(model, new Set(), positions, new Map([['vm:new', { x: 9, y: 9 }]]))
    expect(next?.get('vm:new')).toEqual({ x: 9, y: 9 })
  })
})
