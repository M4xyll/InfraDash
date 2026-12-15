import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { topologyKeys } from '@/features/topology/api'

import { createBatchedInvalidator, TOPIC_INVALIDATIONS } from './invalidation'

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

describe('createBatchedInvalidator', () => {
  it('collapses a burst into one invalidation per key', () => {
    const invalidate = vi.fn()
    const batch = createBatchedInvalidator(invalidate, { waitMs: 500 })
    batch.add([['assets'], ['overview'], ['topology', 'graph']])
    vi.advanceTimersByTime(300)
    batch.add([['assets'], ['status'], ['topology', 'graph']])
    vi.advanceTimersByTime(499)
    expect(invalidate).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    const keys = invalidate.mock.calls.map(([k]) => (k as string[]).join('/')).sort()
    expect(keys).toEqual(['assets', 'overview', 'status', 'topology/graph'])
  })

  it('flushes after maxWaitMs under a continuous stream', () => {
    const invalidate = vi.fn()
    const batch = createBatchedInvalidator(invalidate, { waitMs: 500, maxWaitMs: 2000 })
    for (let t = 0; t < 1900; t += 400) {
      batch.add([['assets']])
      vi.advanceTimersByTime(400)
    }
    expect(invalidate).toHaveBeenCalledTimes(1)
  })

  it('cancel drops pending work', () => {
    const invalidate = vi.fn()
    const batch = createBatchedInvalidator(invalidate)
    batch.add([['ddos']])
    batch.cancel()
    vi.advanceTimersByTime(5000)
    expect(invalidate).not.toHaveBeenCalled()
  })

  it('maps topics to the documented query keys', () => {
    expect(TOPIC_INVALIDATIONS.inventory).toEqual([['assets'], ['topology', 'graph']])
    expect(TOPIC_INVALIDATIONS.status).toEqual([
      ['assets'],
      ['overview'],
      ['status'],
      ['monitors'],
      ['agents'],
    ])
    expect(TOPIC_INVALIDATIONS.ddos).toEqual([['ddos'], ['overview']])
    expect(TOPIC_INVALIDATIONS.metrics).toBeUndefined()
  })

  it('refreshes the topology graph on inventory events, not the saved layouts', () => {
    const [, graphPrefix] = TOPIC_INVALIDATIONS.inventory ?? []
    const startsWith = (key: readonly unknown[]) => graphPrefix?.every((part, i) => key[i] === part)
    expect(startsWith(topologyKeys.graph({}))).toBe(true)
    expect(startsWith(topologyKeys.layouts())).toBe(false)
  })
})
