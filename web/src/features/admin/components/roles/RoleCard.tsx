import { Copy, Lock, ShieldCheck, Users } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { Permission, Role } from '@/api/types'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Badge } from '@/components/ui/Badge'
import { IconButton } from '@/components/ui/IconButton'
import { cn } from '@/lib/cn'

import { summarizePermissions } from '../../lib/permissionMatrix'
import { PermissionSummaryBadge } from '../shared/PermissionSummaryBadge'
import { usePermissionLabels } from '../shared/usePermissionLabels'

const MAX_GROUPS = 4

export interface RoleCardProps {
  role: Role
  catalog: readonly Permission[] | undefined
  onOpen: (role: Role) => void
  /** Omitted when the caller cannot create roles. */
  onDuplicate?: (role: Role) => void
}

/** Role tile: name, kind, members and the areas it grants. */
export function RoleCard({ role, catalog, onOpen, onDuplicate }: RoleCardProps) {
  const { t } = useTranslation('admin')
  const { groupLabel } = usePermissionLabels()
  const summary = useMemo(
    () => summarizePermissions(role.permissions, catalog ?? []),
    [role.permissions, catalog],
  )
  const groups = summary.kind === 'full' ? [] : summary.groups
  return (
    <article
      className={cn(
        'group relative flex min-w-0 flex-1 flex-col gap-3 panel p-4',
        'transition-[border-color,box-shadow] duration-150 hover:border-line-strong hover:shadow-md',
      )}
    >
      <header className="flex items-start gap-3">
        <span
          className={cn(
            'grid size-9 shrink-0 place-items-center rounded-md border [&_svg]:size-4',
            summary.kind === 'full'
              ? 'border-accent-line bg-accent-soft text-accent-ink'
              : 'border-line bg-surface-2 text-fg-subtle',
          )}
          aria-hidden
        >
          {role.is_system ? <Lock /> : <ShieldCheck />}
        </span>
        <div className="min-w-0 flex-1">
          <h3 className="flex items-center gap-2">
            {/* The whole card is clickable through this button's ::after. */}
            <button
              type="button"
              onClick={() => onOpen(role)}
              className="truncate text-left text-md font-semibold text-fg after:absolute after:inset-0 after:rounded-[inherit] after:content-['']"
            >
              {role.name}
            </button>
            {role.is_system ? <Badge tone="neutral">{t('roles.system')}</Badge> : null}
          </h3>
          <p className="mt-0.5 line-clamp-2 min-h-[2lh] text-sm text-fg-subtle">
            {role.description || t('roles.noDescription')}
          </p>
        </div>
        {onDuplicate ? (
          <IconButton
            size="sm"
            icon={<Copy />}
            label={t('roles.duplicate', { name: role.name })}
            onClick={() => onDuplicate(role)}
            className="relative z-raised opacity-0 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100 max-md:opacity-100"
          />
        ) : null}
      </header>
      <div className="flex flex-wrap items-center gap-1.5">
        <PermissionSummaryBadge permissions={role.permissions} catalog={catalog} />
        {groups.slice(0, MAX_GROUPS).map((g) => (
          <Badge key={g} tone="neutral" variant="outline">
            {groupLabel(g)}
          </Badge>
        ))}
        {groups.length > MAX_GROUPS ? (
          <Badge tone="neutral" variant="outline">
            {t('roles.moreGroups', { count: groups.length - MAX_GROUPS })}
          </Badge>
        ) : null}
      </div>
      <footer className="mt-auto flex items-center justify-between gap-3 border-t border-line-subtle pt-3 text-xs text-fg-subtle">
        <span className="inline-flex items-center gap-1.5">
          <Users className="size-3.5" aria-hidden />
          {t('roles.userCount', { count: role.user_count })}
        </span>
        <span className="inline-flex items-center gap-1">
          {t('roles.updated')} <TimeAgo date={role.updated_at} />
        </span>
      </footer>
    </article>
  )
}
