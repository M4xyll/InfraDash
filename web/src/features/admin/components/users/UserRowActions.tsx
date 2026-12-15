import {
  KeyRound,
  Lock,
  MoreHorizontal,
  Pencil,
  ShieldOff,
  Trash2,
  UserCheck,
  UserX,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { User } from '@/api/types'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/DropdownMenu'
import { IconButton } from '@/components/ui/IconButton'
import { Tooltip } from '@/components/ui/Tooltip'

import type { UserAction } from './userActions'

export interface UserRowActionsProps {
  user: User
  isSelf: boolean
  /** The caller holds every permission of the user's role (server guard). */
  manageable: boolean
  onAction: (action: UserAction, user: User) => void
}

/** "⋯" menu of a user row; self and privilege guards are explained, not hidden. */
export function UserRowActions({ user, isSelf, manageable, onAction }: UserRowActionsProps) {
  const { t } = useTranslation('admin')
  const name = user.display_name || user.username
  if (!manageable) {
    return (
      <Tooltip content={t('users.actions.exceeds')}>
        <span className="inline-grid size-7 place-items-center text-fg-faint">
          <Lock className="size-3.5" aria-hidden />
          <span className="sr-only">{t('users.actions.exceeds')}</span>
        </span>
      </Tooltip>
    )
  }
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <IconButton
          size="sm"
          icon={<MoreHorizontal />}
          label={t('users.actions.menu', { name })}
          tooltip={false}
          onClick={(e) => e.stopPropagation()}
        />
      </DropdownMenuTrigger>
      <DropdownMenuContent onClick={(e) => e.stopPropagation()}>
        <DropdownMenuItem icon={<Pencil />} onSelect={() => onAction('edit', user)}>
          {t('users.actions.edit')}
        </DropdownMenuItem>
        <DropdownMenuItem icon={<KeyRound />} onSelect={() => onAction('resetPassword', user)}>
          {t('users.actions.resetPassword')}
        </DropdownMenuItem>
        <DropdownMenuItem
          icon={<ShieldOff />}
          disabled={!user.totp_enabled}
          onSelect={() => onAction('resetTwoFactor', user)}
        >
          {t('users.actions.resetTwoFactor')}
        </DropdownMenuItem>
        <DropdownMenuItem
          icon={user.is_active ? <UserX /> : <UserCheck />}
          disabled={isSelf && user.is_active}
          onSelect={() => onAction('toggleActive', user)}
        >
          {user.is_active ? t('users.actions.deactivate') : t('users.actions.activate')}
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem
          icon={<Trash2 />}
          tone="danger"
          disabled={isSelf}
          onSelect={() => onAction('delete', user)}
        >
          {t('users.actions.delete')}
        </DropdownMenuItem>
        {isSelf ? (
          <DropdownMenuLabel className="max-w-56 pt-2 leading-snug">
            {t('users.actions.selfHint')}
          </DropdownMenuLabel>
        ) : null}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
