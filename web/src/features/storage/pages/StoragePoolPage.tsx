import { ArrowLeft, Database, Plus } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams } from 'react-router'

import { hasStatus } from '@/api/errors'
import { AssetLink } from '@/components/data/AssetLink'
import { useTopbarCrumb } from '@/components/layout/crumbStore'
import { Badge } from '@/components/ui/Badge'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { ErrorState } from '@/components/ui/ErrorState'
import { PageHeader } from '@/components/ui/PageHeader'
import { Skeleton } from '@/components/ui/Skeleton'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { usePool } from '../api'
import { AllocationsSection } from '../components/AllocationsSection'
import { DeletePoolDialog } from '../components/DeletePoolDialog'
import { PoolActionsMenu } from '../components/PoolActionsMenu'
import { PoolCapacity } from '../components/PoolCapacity'
import { PoolFormSheet } from '../components/PoolFormSheet'
import { PoolInfo } from '../components/PoolInfo'
import { PoolTypeBadge } from '../components/PoolTypeBadge'

/** /storage/pools/:id: capacity visual, properties and allocations. */
export function StoragePoolPage() {
  const { t } = useTranslation('storage')
  const { id } = useParams()
  const navigate = useNavigate()
  const canWrite = usePermission(PERMISSIONS.storageWrite)
  const query = usePool(id)
  const pool = query.data
  useTopbarCrumb(pool?.name)
  const [dialog, setDialog] = useState<'edit' | 'delete' | null>(null)
  const [createSignal, setCreateSignal] = useState(0)

  if (query.isPending) {
    return (
      <div aria-hidden className="flex flex-col gap-6">
        <div className="flex flex-col gap-2 pb-5">
          <Skeleton className="h-7 w-48" />
          <Skeleton className="h-4 w-64" />
        </div>
        <Skeleton className="h-52 w-full rounded-lg" />
        <Skeleton className="h-72 w-full rounded-lg" />
      </div>
    )
  }
  if (!pool) {
    if (hasStatus(query.error, 404)) {
      return (
        <EmptyState
          icon={<Database />}
          title={t('pool.notFound')}
          description={t('pool.notFoundHint')}
          action={
            <Button asChild>
              <Link to="/storage">
                <ArrowLeft aria-hidden />
                {t('pool.backToList')}
              </Link>
            </Button>
          }
        />
      )
    }
    return <ErrorState error={query.error} onRetry={() => void query.refetch()} />
  }

  return (
    <>
      <PageHeader
        title={pool.name}
        description={
          pool.asset ? (
            <span className="inline-flex items-center gap-1.5">
              {t('pool.onHost')} <AssetLink asset={pool.asset} />
            </span>
          ) : (
            t('pools.standalone')
          )
        }
        meta={
          <span className="flex items-center gap-1.5">
            <PoolTypeBadge type={pool.type} />
            {pool.shared ? (
              <Badge tone="accent" variant="outline">
                {t('pools.shared')}
              </Badge>
            ) : null}
            {!pool.enabled ? <Badge tone="unknown">{t('pools.disabled')}</Badge> : null}
          </span>
        }
        actions={
          canWrite ? (
            <>
              <PoolActionsMenu
                pool={pool}
                variant="button"
                onEdit={() => setDialog('edit')}
                onDelete={() => setDialog('delete')}
              />
              <Button
                variant="primary"
                icon={<Plus />}
                onClick={() => setCreateSignal((n) => n + 1)}
              >
                {t('allocations.add')}
              </Button>
            </>
          ) : null
        }
      />
      <div className="flex flex-col gap-6">
        <div className="grid gap-4 xl:grid-cols-5">
          <div className="xl:col-span-3">
            <PoolCapacity pool={pool} />
          </div>
          <PoolInfo pool={pool} className="xl:col-span-2" />
        </div>
        <AllocationsSection pool={pool} canWrite={canWrite} createSignal={createSignal} />
      </div>
      {canWrite ? (
        <>
          <PoolFormSheet
            pool={pool}
            open={dialog === 'edit'}
            onOpenChange={(o) => setDialog(o ? 'edit' : null)}
          />
          <DeletePoolDialog
            pool={pool}
            open={dialog === 'delete'}
            onOpenChange={(o) => setDialog(o ? 'delete' : null)}
            onDeleted={() => void navigate('/storage', { replace: true })}
          />
        </>
      ) : null}
    </>
  )
}
