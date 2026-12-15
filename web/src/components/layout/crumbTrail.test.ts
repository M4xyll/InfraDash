import { describe, expect, it } from 'vitest'

import { mergeCrumbs, type TopbarCrumb } from './crumbTrail'

const route: TopbarCrumb[] = [
  { id: 'ipam', label: 'IP addresses', to: '/ipam' },
  { id: 'subnet', label: 'Subnet', to: '/ipam/subnets/1' },
]

describe('mergeCrumbs', () => {
  it('keeps the route crumbs alone', () => {
    expect(mergeCrumbs(route, null)).toEqual(route)
    expect(mergeCrumbs(route, { crumbs: [], replaceRouteCrumb: true })).toEqual(route)
  })

  it('appends a dynamic crumb as plain text', () => {
    expect(
      mergeCrumbs(route, { crumbs: [{ label: '10.0.0.0/24' }], replaceRouteCrumb: false }),
    ).toEqual([...route, { id: 'dynamic-0', label: '10.0.0.0/24', to: '' }])
  })

  it("replaces the page's own crumb with its trail", () => {
    // /assets/:id: "Asset › nginx" becomes the page breadcrumb's path.
    const asset: TopbarCrumb[] = [{ id: 'asset', label: 'Asset', to: '/assets/c' }]
    expect(
      mergeCrumbs(asset, {
        crumbs: [
          { label: 'Servers', to: '/servers' },
          { label: 'pve', to: '/assets/s' },
          { label: 'nginx' },
        ],
        replaceRouteCrumb: true,
      }),
    ).toEqual([
      { id: 'dynamic-0', label: 'Servers', to: '/servers' },
      { id: 'dynamic-1', label: 'pve', to: '/assets/s' },
      { id: 'dynamic-2', label: 'nginx', to: '' },
    ])
  })
})
