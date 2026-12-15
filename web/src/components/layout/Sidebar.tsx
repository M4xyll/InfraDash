import { PanelLeftClose, PanelLeftOpen } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { Logo } from '@/components/brand/Logo'
import { Tooltip } from '@/components/ui/Tooltip'
import { cn } from '@/lib/cn'
import { useInstanceName } from '@/lib/hooks/useInstanceName'

import { FleetStrip } from './FleetStrip'
import { SidebarNav } from './SidebarNav'
import { useSidebarCollapsed } from './sidebarState'

/** Desktop sidebar: logo, fleet strip, navigation, collapse toggle (persisted). */
export function Sidebar() {
  const { t } = useTranslation()
  const [collapsed, setCollapsed] = useSidebarCollapsed()
  const instance = useInstanceName()
  const toggleLabel = collapsed ? t('layout:sidebar.expand') : t('layout:sidebar.collapse')
  return (
    <aside
      className={cn(
        'sticky top-0 z-sidebar hidden h-dvh shrink-0 flex-col border-r border-line-subtle bg-bg transition-[width] duration-200 ease-out lg:flex',
        collapsed ? 'w-(--sidebar-width-collapsed)' : 'w-(--sidebar-width)',
      )}
    >
      <div
        className={cn(
          'flex h-(--topbar-height) shrink-0 items-center',
          collapsed ? 'justify-center' : 'px-4',
        )}
      >
        <Link
          to="/"
          className="flex min-w-0 items-center gap-2 rounded-sm"
          aria-label={t('layout:home')}
        >
          <Logo size={22} markOnly={collapsed} />
        </Link>
        {!collapsed && instance !== 'InfraDash' ? (
          <span
            className="ml-2 truncate rounded-xs border border-line px-1.5 text-2xs text-fg-subtle"
            title={instance}
          >
            {instance}
          </span>
        ) : null}
      </div>
      <FleetStrip collapsed={collapsed} />
      <div className="scrollbar-none min-h-0 flex-1 overflow-y-auto pt-1">
        <SidebarNav collapsed={collapsed} />
      </div>
      <div
        className={cn(
          'shrink-0 border-t border-line-subtle p-2',
          collapsed && 'flex justify-center',
        )}
      >
        <Tooltip content={toggleLabel} side="right" disabled={!collapsed}>
          <button
            type="button"
            onClick={() => setCollapsed(!collapsed)}
            aria-label={toggleLabel}
            aria-expanded={!collapsed}
            className={cn(
              'flex h-8 items-center gap-2.5 rounded-md px-2.5 text-sm text-fg-subtle transition-colors hover:bg-surface-2 hover:text-fg',
              collapsed ? 'w-8 justify-center px-0' : 'w-full',
            )}
          >
            {collapsed ? (
              <PanelLeftOpen className="size-4" aria-hidden />
            ) : (
              <PanelLeftClose className="size-4" aria-hidden />
            )}
            {collapsed ? null : <span>{t('layout:sidebar.collapse')}</span>}
          </button>
        </Tooltip>
      </div>
    </aside>
  )
}
