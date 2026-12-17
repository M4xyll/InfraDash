import { describe, expect, it } from 'vitest'

import { PERMISSIONS } from '@/lib/permissions'

import { visibleTabs } from './detailTabs'

const all = [PERMISSIONS.all]

describe('visibleTabs', () => {
  it('shows the energy tab on servers only', () => {
    expect(visibleTabs('server', all)).toContain('energy')
    expect(visibleTabs('vm', all)).not.toContain('energy')
    expect(visibleTabs('container', all)).not.toContain('energy')
  })

  it('needs energy:read for the energy tab', () => {
    expect(visibleTabs('server', [PERMISSIONS.storageRead])).not.toContain('energy')
    expect(visibleTabs('server', [PERMISSIONS.energyRead])).toContain('energy')
  })

  it('hides the tabs of switched-off modules', () => {
    const tabs = visibleTabs('server', all, (f) => f === 'backups')
    expect(tabs).toContain('backups')
    expect(tabs).not.toContain('energy')
    expect(visibleTabs('server', all, () => false)).not.toContain('backups')
    expect(visibleTabs('server', all, () => false)).toContain('storage')
  })
})
