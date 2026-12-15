import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { User } from '@/api/types'
import { Select, type SelectOption } from '@/components/ui/Select'

/** Owner filter value: every user, the caller, or one user id. */
export type TokenOwner = 'all' | 'me' | (string & {})

export interface TokenOwnerSelectProps {
  value: TokenOwner
  onChange: (value: TokenOwner) => void
  users: readonly User[] | undefined
  selfId: string | undefined
}

/** Whose tokens the table shows (users:read only). */
export function TokenOwnerSelect({ value, onChange, users, selfId }: TokenOwnerSelectProps) {
  const { t } = useTranslation('admin')
  const options = useMemo<SelectOption[]>(
    () => [
      { value: 'all', label: t('tokens.owner.all') },
      { value: 'me', label: t('tokens.owner.me') },
      ...(users ?? [])
        .filter((u) => u.id !== selfId)
        .map((u) => ({
          value: u.id,
          label: u.display_name || u.username,
          textValue: `${u.display_name} ${u.username}`,
          description: u.username,
        })),
    ],
    [users, selfId, t],
  )
  return (
    <Select
      aria-label={t('tokens.owner.label')}
      value={value}
      onValueChange={onChange}
      options={options}
      className="w-56"
    />
  )
}
