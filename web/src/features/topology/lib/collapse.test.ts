import { describe, expect, it } from 'vitest'

import { sampleGraph } from '../test/fixtures'
import { filterCollapsed, isCollapsible, persistableCollapsed, toggleCollapsed } from './collapse'
import { buildModel } from './model'

const model = buildModel(sampleGraph())

describe('filterCollapsed', () => {
  it('shows everything when nothing is collapsed', () => {
    const subset = filterCollapsed(model, new Set())
    expect(subset.order).toHaveLength(model.nodes.length)
    expect(subset.edges).toHaveLength(model.edges.length)
    expect(subset.hiddenCounts.size).toBe(0)
  })

  it('hides every descendant of a collapsed node and the edges touching them', () => {
    const subset = filterCollapsed(model, new Set(['server:a']))
    expect(subset.ids.has('server:a')).toBe(true)
    expect(subset.ids.has('vm:a1')).toBe(false)
    expect(subset.ids.has('container:c1')).toBe(false)
    expect(subset.ids.has('vm:a2')).toBe(false)
    // Not a containment child: the backup target stays.
    expect(subset.ids.has('backup_target:t1')).toBe(true)
    expect(subset.hiddenCounts.get('server:a')).toBe(3)
    expect(subset.edges.some((e) => e.target === 'vm:a1')).toBe(false)
    expect(subset.edges.some((e) => e.type === 'backup')).toBe(true)
  })

  it('keeps graph order for the visible nodes', () => {
    const subset = filterCollapsed(model, new Set(['vm:a1']))
    expect(subset.order).toEqual(model.nodes.map((n) => n.id).filter((id) => id !== 'container:c1'))
  })

  it('reports no count for a collapsed node inside a hidden subtree', () => {
    const subset = filterCollapsed(model, new Set(['location:paris', 'vm:a1']))
    expect(subset.hiddenCounts.get('location:paris')).toBe(5)
    expect(subset.hiddenCounts.has('vm:a1')).toBe(false)
    expect(subset.ids.has('server:b')).toBe(true)
  })

  it('expanding again restores the hidden nodes', () => {
    const collapsed = toggleCollapsed(new Set(), 'server:a')
    expect(filterCollapsed(model, collapsed).ids.has('vm:a1')).toBe(false)
    const expanded = toggleCollapsed(collapsed, 'server:a')
    expect(expanded.size).toBe(0)
    expect(filterCollapsed(model, expanded).ids.has('vm:a1')).toBe(true)
  })
})

describe('isCollapsible', () => {
  it('needs a collapsible type with children', () => {
    expect(isCollapsible(model, 'server:a')).toBe(true)
    expect(isCollapsible(model, 'location:paris')).toBe(true)
    expect(isCollapsible(model, 'vm:a2')).toBe(false)
    expect(isCollapsible(model, 'internet')).toBe(false)
    expect(isCollapsible(model, 'missing')).toBe(false)
  })
})

describe('persistableCollapsed', () => {
  it('drops ids that cannot fold, keeps ids absent from a filtered graph', () => {
    const ids = new Set(['vm:a2', 'server:a', 'server:elsewhere'])
    expect(persistableCollapsed(model, ids)).toEqual(['server:a', 'server:elsewhere'])
    expect(persistableCollapsed(null, ids)).toEqual(['server:a', 'server:elsewhere', 'vm:a2'])
  })
})
