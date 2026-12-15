import { KeyRound, LogOut, UserRound } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'

import { Avatar } from '@/components/ui/Avatar'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/DropdownMenu'
import { LazyChangePasswordDialog } from '@/features/auth/components/LazyChangePasswordDialog'
import { useLogout, useMe } from '@/features/auth/api'

/** Avatar menu: profile, password, sign out. */
export function UserMenu() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { data: me } = useMe()
  const logout = useLogout()
  const [passwordOpen, setPasswordOpen] = useState(false)
  if (!me) return null
  const user = me.user
  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <button
            type="button"
            aria-label={t('layout:user.menu', { name: user.display_name || user.username })}
            className="rounded-full transition-shadow hover:ring-2 hover:ring-line-strong"
          >
            <Avatar name={user.display_name || user.username} size="sm" />
          </button>
        </DropdownMenuTrigger>
        <DropdownMenuContent className="w-60">
          <div className="flex items-center gap-2.5 px-2 py-2">
            <Avatar name={user.display_name || user.username} size="md" />
            <div className="min-w-0">
              <div className="truncate text-sm font-medium text-fg">
                {user.display_name || user.username}
              </div>
              <div className="truncate text-xs text-fg-subtle">{user.email}</div>
            </div>
          </div>
          <div className="px-2 pb-2">
            <span className="inline-flex h-5 items-center rounded-xs border border-line px-1.5 text-2xs text-fg-subtle">
              {user.role.name}
            </span>
          </div>
          <DropdownMenuSeparator />
          <DropdownMenuItem icon={<UserRound />} onSelect={() => void navigate('/profile')}>
            {t('layout:user.profile')}
          </DropdownMenuItem>
          {me.auth_method === 'session' ? (
            <DropdownMenuItem icon={<KeyRound />} onSelect={() => setPasswordOpen(true)}>
              {t('layout:user.changePassword')}
            </DropdownMenuItem>
          ) : null}
          <DropdownMenuSeparator />
          <DropdownMenuItem
            icon={<LogOut />}
            onSelect={() =>
              logout.mutate(undefined, {
                onSettled: () => void navigate('/login', { replace: true }),
              })
            }
          >
            {t('layout:user.signOut')}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      <LazyChangePasswordDialog open={passwordOpen} onOpenChange={setPasswordOpen} />
    </>
  )
}
