import { Infinity as InfinityIcon, Eye, ShieldOff, SlidersHorizontal } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { Permission } from '@/api/types'
import { Badge } from '@/components/ui/Badge'
import { Tooltip } from '@/components/ui/Tooltip'

import { summarizePermissions } from '../../lib/permissionMatrix'
import { usePermissionLabels } from './usePermissionLabels'

export interface PermissionSummaryBadgeProps {
  permissions: readonly string[]
  /** Catalog used to count and group; the badge still renders without it. */
  catalog: readonly Permission[] | undefined
}

/** One-badge summary of a permission set, with the touched areas in a tooltip. */
export function PermissionSummaryBadge({ permissions, catalog }: PermissionSummaryBadgeProps) {
  const { t } = useTranslation('admin')
  const { groupLabel } = usePermissionLabels()
  const summary = useMemo(
    () => summarizePermissions(permissions, catalog ?? []),
    [permissions, catalog],
  )
  const count = summary.kind === 'full' ? summary.total : permissions.length
  const badge =
    summary.kind === 'full' ? (
      <Badge tone="accent" icon={<InfinityIcon />}>
        {t('permissions.summary.full')}
      </Badge>
    ) : summary.kind === 'none' ? (
      <Badge tone="neutral" icon={<ShieldOff />}>
        {t('permissions.summary.none')}
      </Badge>
    ) : summary.kind === 'readOnly' ? (
      <Badge tone="neutral" icon={<Eye />}>
        {t('permissions.summary.readOnly', { count })}
      </Badge>
    ) : (
      <Badge tone="neutral" icon={<SlidersHorizontal />}>
        {t('permissions.summary.custom', { count })}
      </Badge>
    )
  if (summary.groups.length === 0 || summary.kind === 'full') return badge
  return (
    <Tooltip content={summary.groups.map(groupLabel).join(' · ')}>
      <span className="inline-flex rounded-sm">{badge}</span>
    </Tooltip>
  )
}
