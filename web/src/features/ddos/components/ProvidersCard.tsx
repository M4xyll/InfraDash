import { ArrowRight, Plug } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { DDoSSummary } from '@/api/types'
import { StatusBadge } from '@/components/data/StatusBadge'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Can } from '@/components/auth/Can'
import { Card, CardHeader } from '@/components/ui/Card'
import { SkeletonText } from '@/components/ui/Skeleton'
import { PERMISSIONS } from '@/lib/permissions'

import { ProviderType } from './ProviderType'

/** Mitigation providers feeding the page, with their sync state. */
export function ProvidersCard({
  providers,
  loading,
}: {
  providers: DDoSSummary['providers'] | undefined
  loading: boolean
}) {
  const { t } = useTranslation('ddos')
  return (
    <Card className="h-full">
      <CardHeader
        icon={<Plug />}
        title={t('providers.title')}
        description={t('providers.description')}
        actions={
          <Can perm={PERMISSIONS.integrationsRead}>
            <Link
              to="/integrations"
              className="inline-flex items-center gap-1 text-xs font-medium text-accent-ink underline-offset-2 hover:underline"
            >
              {t('providers.manage')}
              <ArrowRight className="size-3" aria-hidden />
            </Link>
          </Can>
        }
      />
      {loading && !providers ? (
        <SkeletonText lines={3} className="p-4" />
      ) : providers && providers.length > 0 ? (
        <ul className="divide-y divide-line-subtle">
          {providers.map((p) => (
            <li key={p.id} className="flex items-center gap-3 px-4 py-2.5">
              <div className="flex min-w-0 flex-1 flex-col">
                <span className="truncate text-sm font-medium text-fg">{p.name}</span>
                <span className="truncate text-xs text-fg-subtle">
                  <ProviderType type={p.type} />
                  {' · '}
                  {p.last_sync_at ? (
                    <>
                      {t('providers.synced')} <TimeAgo date={p.last_sync_at} />
                    </>
                  ) : (
                    t('providers.neverSynced')
                  )}
                </span>
              </div>
              <StatusBadge kind="integration" status={p.status} />
            </li>
          ))}
        </ul>
      ) : (
        <p className="px-4 py-6 text-center text-sm text-fg-subtle">{t('providers.none')}</p>
      )}
    </Card>
  )
}
