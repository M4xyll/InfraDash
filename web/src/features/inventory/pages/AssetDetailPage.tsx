import { SearchX } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'

import { hasStatus } from '@/api/errors'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { ErrorState } from '@/components/ui/ErrorState'
import { useTopbarTrail } from '@/components/layout/crumbStore'
import { useDocumentTitle } from '@/lib/hooks/useDocumentTitle'

import { useAssetDetail } from '../api'
import { AssetDetailView } from '../components/detail/AssetDetailView'
import { DetailSkeleton } from '../components/detail/DetailSkeleton'
import { useAssetBreadcrumbs } from '../hooks/useAssetBreadcrumbs'

/** /assets/:id: detail of a server, VM or container. */
export function AssetDetailPage() {
  const { t } = useTranslation('inventory')
  const { id } = useParams()
  const query = useAssetDetail(id)
  const asset = query.data
  // Same path as the page breadcrumb ("Servers › pve › web"), not "Asset › web".
  useTopbarTrail(useAssetBreadcrumbs(asset))
  useDocumentTitle(asset?.name ?? t('asset.title'))

  if (query.isPending) return <DetailSkeleton />
  if (query.error || !asset) {
    if (hasStatus(query.error, 404)) {
      return (
        <EmptyState
          icon={<SearchX />}
          title={t('asset.notFoundTitle')}
          description={t('asset.notFoundDescription')}
          action={
            <Button asChild variant="primary">
              <Link to="/servers">{t('asset.backToServers')}</Link>
            </Button>
          }
        />
      )
    }
    return <ErrorState error={query.error} onRetry={() => void query.refetch()} />
  }
  return <AssetDetailView asset={asset} />
}
