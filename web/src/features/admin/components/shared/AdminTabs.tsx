import { KeyRound, ShieldCheck, Users } from 'lucide-react'
import { motion } from 'motion/react'
import { useId } from 'react'
import { useTranslation } from 'react-i18next'
import { NavLink } from 'react-router'

import { usePermission } from '@/lib/hooks/usePermission'
import { cn } from '@/lib/cn'
import { PERMISSIONS } from '@/lib/permissions'

const TABS = [
  { to: '/admin/users', labelKey: 'users.title', icon: Users, needsUsersRead: true },
  { to: '/admin/roles', labelKey: 'roles.title', icon: ShieldCheck, needsUsersRead: true },
  { to: '/admin/tokens', labelKey: 'tokens.title', icon: KeyRound, needsUsersRead: false },
] as const

/** Sub-navigation of access management (users, roles, API tokens). */
export function AdminTabs({ className }: { className?: string }) {
  const { t } = useTranslation('admin')
  const layoutId = useId()
  const canReadUsers = usePermission(PERMISSIONS.usersRead)
  const tabs = TABS.filter((tab) => canReadUsers || !tab.needsUsersRead)
  if (tabs.length < 2) return null
  return (
    <nav
      aria-label={t('access.navigation')}
      className={cn(
        'mb-5 scrollbar-none flex items-center gap-1 overflow-x-auto border-b border-line',
        className,
      )}
    >
      {tabs.map(({ to, labelKey, icon: Icon }) => (
        <NavLink
          key={to}
          to={to}
          className={({ isActive }) =>
            cn(
              'relative -mb-px inline-flex h-9 shrink-0 items-center gap-1.5 rounded-t-sm px-2.5 text-sm font-medium',
              'transition-colors duration-150 hover:text-fg focus-visible:outline-offset-[-2px]',
              isActive ? 'text-fg' : 'text-fg-subtle',
            )
          }
        >
          {({ isActive }) => (
            <>
              <Icon className="size-4" aria-hidden />
              {t(labelKey)}
              {isActive ? (
                <motion.span
                  layoutId={layoutId}
                  className="absolute inset-x-1.5 -bottom-px h-0.5 rounded-full bg-accent"
                  transition={{ type: 'spring', stiffness: 520, damping: 40 }}
                />
              ) : null}
            </>
          )}
        </NavLink>
      ))}
    </nav>
  )
}
