import { describe, expect, it } from 'vitest'

import type { OverviewProblem } from '@/api/types'

import { downIds, newOutages } from './outages'

const p = (id: string, status: OverviewProblem['status']): OverviewProblem => ({
  id,
  kind: 'server',
  name: id,
  status,
  status_reason: '',
  status_changed_at: null,
  parent_name: null,
  location_name: null,
})

describe('newOutages', () => {
  it('never rings on the first snapshot', () => {
    expect(newOutages(null, [p('a', 'down')])).toEqual([])
  })

  it('reports assets that just went down, not degraded ones or known outages', () => {
    const previous = downIds([p('a', 'down'), p('b', 'degraded')])
    const next = newOutages(previous, [p('a', 'down'), p('b', 'down'), p('c', 'degraded')])
    expect(next.map((x) => x.id)).toEqual(['b'])
  })

  it('rings again when an asset recovers then fails again', () => {
    const recovered = downIds([])
    expect(newOutages(recovered, [p('a', 'down')]).map((x) => x.id)).toEqual(['a'])
  })
})
