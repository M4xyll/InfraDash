import { Plug } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { Integration, IntegrationType } from '@/api/types'
import { EmptyState } from '@/components/ui/EmptyState'
import { Skeleton } from '@/components/ui/Skeleton'

import type { CheckKind } from './IntegrationCheckDialog'
import { IntegrationRow } from './IntegrationRow'

export interface IntegrationListProps {
  integrations: readonly Integration[] | undefined
  loading: boolean
  typeById: ReadonlyMap<string, IntegrationType>
  canWrite: boolean
  onOpen: (integration: Integration) => void
  onToggle: (integration: Integration, enabled: boolean) => void
  onCheck: (integration: Integration, kind: CheckKind) => void
  onDelete: (integration: Integration) => void
}

/** Configured integrations, sorted by name, with loading and empty states. */
export function IntegrationList({
  integrations,
  loading,
  typeById,
  ...rowProps
}: IntegrationListProps) {
  const { t } = useTranslation('integrations')

  if (loading && !integrations) {
    return (
      <div className="divide-y divide-line-subtle panel" aria-hidden>
        {Array.from({ length: 3 }, (_, i) => (
          <div key={i} className="flex items-center gap-3 px-4 py-4">
            <Skeleton className="size-9 rounded-md" />
            <div className="flex flex-1 flex-col gap-1.5">
              <Skeleton className="h-3.5 w-40" />
              <Skeleton className="h-3 w-24" />
            </div>
            <Skeleton className="h-5 w-20" />
          </div>
        ))}
      </div>
    )
  }

  if (!integrations || integrations.length === 0) {
    return (
      <div className="panel">
        <EmptyState
          size="compact"
          icon={<Plug />}
          title={t('list.emptyTitle')}
          description={rowProps.canWrite ? t('list.emptyDescription') : t('list.emptyReadOnly')}
        />
      </div>
    )
  }

  const sorted = [...integrations].sort((a, b) => a.name.localeCompare(b.name))
  return (
    <ul
      className="divide-y divide-line-subtle overflow-hidden panel"
      aria-busy={loading || undefined}
    >
      {sorted.map((integration) => (
        <IntegrationRow
          key={integration.id}
          integration={integration}
          type={typeById.get(integration.type)}
          {...rowProps}
        />
      ))}
    </ul>
  )
}
