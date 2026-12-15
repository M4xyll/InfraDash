import { describe, expect, it } from 'vitest'

import type { AssetInterface, MetricPoint } from '@/api/types'

import { allocateSchema, emptyAllocation, toAllocateRequest } from './allocateSchema'
import { assetBreadcrumbs } from './breadcrumbs'
import { parseTab, visibleTabs } from './detailTabs'
import { sortInterfaces } from './interfaces'
import { hasSeries, latestMemoryTotal, toMetricChartPoints } from './metricsChart'
import { parseView } from './viewMode'

describe('detail tabs', () => {
  it('shows each related tab only with its read permission', () => {
    expect(visibleTabs('server', ['assets:read'])).toEqual(['overview', 'children'])
    expect(visibleTabs('container', ['*'])).toEqual([
      'overview',
      'metrics',
      'network',
      'storage',
      'backups',
      'monitoring',
    ])
    expect(visibleTabs('vm', ['assets:read', 'ipam:read'])).toEqual([
      'overview',
      'children',
      'network',
    ])
  })

  it('falls back to overview for unknown or hidden tabs', () => {
    expect(parseTab('storage', ['overview', 'storage'])).toBe('storage')
    expect(parseTab('storage', ['overview'])).toBe('overview')
    expect(parseTab(null, ['overview'])).toBe('overview')
  })
})

describe('parseView', () => {
  it('only offers the tree on servers', () => {
    expect(parseView('tree', 'server')).toBe('tree')
    expect(parseView('tree', 'vm')).toBe('table')
    expect(parseView('cards', 'container')).toBe('cards')
    expect(parseView(null, 'server')).toBe('table')
  })
})

describe('metric chart points', () => {
  const point = (over: Partial<MetricPoint>): MetricPoint => ({
    ts: '2026-01-01T00:00:00Z',
    cpu_pct: null,
    mem_used: null,
    mem_total: null,
    disk_used: null,
    disk_total: null,
    net_rx_bps: null,
    net_tx_bps: null,
    load1: null,
    ...over,
  })

  it('derives memory and disk percentages', () => {
    const [p] = toMetricChartPoints([
      point({ mem_used: 4, mem_total: 16, disk_used: 1, disk_total: 4 }),
    ])
    expect(p?.mem_pct).toBe(25)
    expect(p?.disk_pct).toBe(25)
  })

  it('detects empty series and the latest memory total', () => {
    const points = [point({ mem_total: 8 }), point({ mem_total: 16 }), point({})]
    expect(hasSeries(toMetricChartPoints(points), 'load1')).toBe(false)
    expect(latestMemoryTotal(points)).toBe(16)
    expect(latestMemoryTotal([])).toBeNull()
  })
})

describe('allocation form', () => {
  it('requires a subnet and never marks a reservation as primary', () => {
    expect(allocateSchema.safeParse(emptyAllocation(false)).success).toBe(false)
    const v = allocateSchema.parse({
      ...emptyAllocation(false),
      subnet_id: 's1',
      status: 'reserved',
    })
    expect(v.is_primary).toBe(true)
    expect(toAllocateRequest('a1', v)).toEqual({
      status: 'reserved',
      asset_id: 'a1',
      dns_name: '',
      description: '',
      is_primary: false,
    })
  })

  it('proposes primary only when the asset has none', () => {
    expect(emptyAllocation(true).is_primary).toBe(false)
    expect(emptyAllocation(false).is_primary).toBe(true)
  })
})

describe('sortInterfaces', () => {
  const iface = (name: string, over: Partial<AssetInterface> = {}): AssetInterface => ({
    name,
    mac: '',
    addresses: [],
    mtu: null,
    speed_mbps: null,
    is_up: true,
    is_uplink: false,
    is_virtual: false,
    rx_bps: 0,
    tx_bps: 0,
    updated_at: '',
    ...over,
  })

  it('puts uplinks first and virtual interfaces last', () => {
    const sorted = sortInterfaces([
      iface('veth1', { is_virtual: true }),
      iface('eno2', { is_up: false }),
      iface('eno10'),
      iface('vmbr0', { is_uplink: true, is_virtual: true }),
      iface('eno1', { is_uplink: true }),
    ])
    expect(sorted.map((i) => i.name)).toEqual(['eno1', 'vmbr0', 'eno10', 'eno2', 'veth1'])
  })
})

describe('assetBreadcrumbs', () => {
  it('starts at the list of the root kind', () => {
    const crumbs = assetBreadcrumbs(
      {
        kind: 'container',
        name: 'nginx',
        ancestors: [
          { id: 's', kind: 'server', name: 'pve', status: 'up' },
          { id: 'v', kind: 'vm', name: 'web', status: 'up' },
        ],
      },
      (k) => k,
    )
    expect(crumbs).toEqual([
      { label: 'server', to: '/servers' },
      { label: 'pve', to: '/assets/s' },
      { label: 'web', to: '/assets/v' },
      { label: 'nginx' },
    ])
  })
})
