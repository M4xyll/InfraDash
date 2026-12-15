import { useTranslation } from 'react-i18next'

import type { User } from '@/api/types'
import { Avatar } from '@/components/ui/Avatar'
import { Badge } from '@/components/ui/Badge'

/** Avatar initials, display name and username (with a "you" marker for the caller). */
export function UserIdentity({ user, isSelf }: { user: User; isSelf: boolean }) {
  const { t } = useTranslation('admin')
  const name = user.display_name || user.username
  return (
    // Capped width: table cells grow with their content, so long names would push
    // the role and actions columns off small screens instead of truncating.
    <span className="flex max-w-44 min-w-0 items-center gap-2.5 sm:max-w-72">
      <Avatar name={name} size="md" />
      <span className="flex min-w-0 flex-col">
        <span className="flex min-w-0 items-center gap-1.5">
          <span className="truncate font-medium text-fg" title={name}>
            {name}
          </span>
          {isSelf ? <Badge tone="accent">{t('users.you')}</Badge> : null}
        </span>
        <span className="truncate font-mono text-2xs text-fg-subtle">{user.username}</span>
      </span>
    </span>
  )
}
