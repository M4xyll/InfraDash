import { useTranslation } from 'react-i18next'
import { Link, useLocation } from 'react-router'

import { useOverview } from '@/api/hooks/useOverview'
import { Tooltip } from '@/components/ui/Tooltip'
import { cn } from '@/lib/cn'
import { useFeatures } from '@/lib/hooks/useFeatures'
import { usePermissions } from '@/lib/hooks/usePermission'
import { hasPermission } from '@/lib/permissions'

import { isNavItemActive, visibleNavGroups, type NavItem } from './navigation'

export interface SidebarNavProps {
  collapsed?: boolean
  /** Called after navigating (closes the mobile drawer). */
  onNavigate?: () => void
}

/** Permission-filtered navigation groups. */
export function SidebarNav({ collapsed = false, onNavigate }: SidebarNavProps) {
  const { t } = useTranslation()
  const { pathname } = useLocation()
  const permissions = usePermissions()
  const { enabled } = useFeatures()
  const groups = visibleNavGroups((perm) => hasPermission(permissions, perm), enabled)
  const { data: overview } = useOverview()
  const badges: Record<NonNullable<NavItem['badge']>, number> = {
    downAssets: overview?.assets.by_status.down ?? 0,
  }

  return (
    <nav aria-label={t('layout:nav.label')} className="flex flex-col gap-4 px-2 pb-4">
      {groups.map((group) => (
        <div key={group.id} className="flex flex-col gap-px">
          {collapsed ? (
            <div aria-hidden className="mx-3 mb-1 h-px bg-line-subtle first:hidden" />
          ) : (
            <div className="px-2.5 pb-1 text-2xs font-medium text-fg-faint">
              {t(group.labelKey)}
            </div>
          )}
          <ul className="flex flex-col gap-px">
            {group.items.map((item) => {
              const active = isNavItemActive(item, pathname)
              const badge = item.badge ? badges[item.badge] : 0
              const label = t(item.labelKey)
              const link = (
                <Link
                  to={item.to}
                  onClick={onNavigate}
                  aria-current={active ? 'page' : undefined}
                  className={cn(
                    'group relative flex h-8 items-center gap-2.5 rounded-md px-2.5 text-sm transition-colors duration-150',
                    active
                      ? 'bg-surface-2 text-fg'
                      : 'text-fg-muted hover:bg-surface-2/60 hover:text-fg',
                    collapsed && 'justify-center px-0',
                  )}
                >
                  {active ? (
                    <span
                      aria-hidden
                      className="absolute top-1.5 bottom-1.5 -left-2 w-0.5 rounded-r-full bg-accent"
                    />
                  ) : null}
                  <item.icon
                    aria-hidden
                    className={cn(
                      'size-4 shrink-0 transition-colors',
                      active ? 'text-accent-ink' : 'text-fg-subtle group-hover:text-fg-muted',
                    )}
                  />
                  {collapsed ? (
                    <span className="sr-only">{label}</span>
                  ) : (
                    <span className="flex-1 truncate">{label}</span>
                  )}
                  {badge > 0 ? (
                    // A span cannot carry an aria-label (ARIA prohibits naming
                    // generic elements): the count is shown, the sentence read.
                    <>
                      <span
                        aria-hidden
                        className={cn(
                          'grid min-w-4.5 place-items-center rounded-full bg-down-solid px-1 numeric text-[0.65rem] leading-4 font-semibold text-white',
                          collapsed &&
                            'absolute top-0.5 right-0.5 min-w-3.5 px-0.5 text-[0.55rem] leading-3.5',
                        )}
                      >
                        {badge > 99 ? '99+' : badge}
                      </span>
                      <span className="sr-only">{t('layout:nav.downBadge', { count: badge })}</span>
                    </>
                  ) : null}
                </Link>
              )
              return (
                <li key={item.id}>
                  {collapsed ? (
                    <Tooltip content={label} side="right">
                      {link}
                    </Tooltip>
                  ) : (
                    link
                  )}
                </li>
              )
            })}
          </ul>
        </div>
      ))}
    </nav>
  )
}
