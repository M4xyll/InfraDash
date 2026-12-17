import { describe, expect, it } from 'vitest'

import { PERMISSIONS } from '@/lib/permissions'

import { visibleTabs } from './detailTabs'

const all = [PERMISSIONS.all]

describe('visibleTabs', () => {
  it('shows every tab of a server by default', () => {
    expect(visibleTabs('server', all)).toEqual([
      'overview',
      'metrics',
      'children',
      'network',
      'storage',
      'backups',
      'monitoring',
    ])
    expect(visibleTabs('container', all)).not.toContain('children')
  })

  it('hides the tabs of switched-off modules', () => {
    expect(visibleTabs('server', all, (f) => f === 'backups')).toContain('backups')
    const tabs = visibleTabs('server', all, () => false)
    expect(tabs).not.toContain('backups')
    expect(tabs).toContain('storage')
  })
})
