import { Bot, FilterX, Plus } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { AssetKind } from '@/api/types'
import { AssetIcon } from '@/components/data/AssetIcon'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { canHaveAgent, KIND_SECTION } from '../../lib/kinds'

export interface ListEmptyStateProps {
  kind: AssetKind
  filtered: boolean
  onClearFilters: () => void
  onCreate: () => void
  size?: 'compact' | 'default'
}

/** Empty list: "nothing yet" with next steps, or "no match" with a way out of the filters. */
export function ListEmptyState({
  kind,
  filtered,
  onClearFilters,
  onCreate,
  size = 'default',
}: ListEmptyStateProps) {
  const { t } = useTranslation('inventory')
  const canWrite = usePermission(PERMISSIONS.assetsWrite)
  const canEnroll = usePermission(PERMISSIONS.agentsWrite)
  const section = KIND_SECTION[kind]
  if (filtered) {
    return (
      <EmptyState
        size="compact"
        icon={<FilterX />}
        title={t(`${section}.emptyFiltered`)}
        description={t('empty.filteredHint')}
        action={
          <Button size="sm" onClick={onClearFilters}>
            {t('common:filters.clearAll')}
          </Button>
        }
      />
    )
  }
  return (
    <EmptyState
      size={size}
      icon={<AssetIcon kind={kind} />}
      title={t(`${section}.emptyTitle`)}
      description={t(`${section}.emptyDescription`)}
      action={
        canWrite ? (
          <Button variant="primary" size="sm" icon={<Plus />} onClick={onCreate}>
            {t(`${section}.add`)}
          </Button>
        ) : null
      }
      secondaryAction={
        canEnroll && canHaveAgent(kind) ? (
          <Button asChild size="sm" variant="ghost">
            <Link to="/agents?create=1">
              <Bot aria-hidden />
              {t('empty.installAgent')}
            </Link>
          </Button>
        ) : null
      }
    />
  )
}
