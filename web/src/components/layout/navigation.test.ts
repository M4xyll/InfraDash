import { describe, expect, it } from 'vitest'

import { PERMISSIONS } from '@/lib/permissions'

import { isNavItemActive, NAV_GROUPS, visibleNavGroups, type NavItem } from './navigation'

const item = (id: string): NavItem => {
  const found = NAV_GROUPS.flatMap((g) => g.items).find((i) => i.id === id)
  if (!found) throw new Error(`no nav item ${id}`)
  return found
}

describe('navigation', () => {
  it('matches the dashboard only on "/"', () => {
    expect(isNavItemActive(item('dashboard'), '/')).toBe(true)
    expect(isNavItemActive(item('dashboard'), '/servers')).toBe(false)
  })

  it('keeps sections active on sub-pages', () => {
    expect(isNavItemActive(item('ipam'), '/ipam/subnets/42')).toBe(true)
    expect(isNavItemActive(item('servers'), '/servers')).toBe(true)
  })

  it('does not mark Monitors active on the Events page', () => {
    expect(isNavItemActive(item('monitors'), '/monitoring/events')).toBe(false)
    expect(isNavItemActive(item('events'), '/monitoring/events')).toBe(true)
    expect(isNavItemActive(item('monitors'), '/monitoring/123')).toBe(true)
  })

  it('groups access management pages under one item', () => {
    expect(isNavItemActive(item('access'), '/admin/roles')).toBe(true)
    expect(isNavItemActive(item('access'), '/admin/tokens')).toBe(true)
    expect(isNavItemActive(item('access'), '/admin/audit')).toBe(false)
  })

  it('hides items without permission and drops empty groups', () => {
    const groups = visibleNavGroups((p) => p === PERMISSIONS.ipamRead)
    expect(groups.map((g) => g.id)).toEqual(['network'])
    expect(groups[0]?.items.map((i) => i.id)).toEqual(['ipam'])
    expect(visibleNavGroups(() => true).flatMap((g) => g.items)).toHaveLength(
      NAV_GROUPS.flatMap((g) => g.items).length,
    )
  })

  it('hides the items of switched-off modules', () => {
    const ids = visibleNavGroups(
      () => true,
      (f) => f === 'ddos',
    ).flatMap((g) => g.items.map((i) => i.id))
    expect(ids).toContain('ddos')
    expect(ids).not.toContain('backups')
    expect(ids).not.toContain('energy')
    expect(ids).toContain('storage')
  })
})
