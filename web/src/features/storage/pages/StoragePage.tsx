import { Plus } from 'lucide-react'
import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { StoragePool } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { PageHeader } from '@/components/ui/PageHeader'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'
import { useFeature } from '@/lib/hooks/useFeatures'

import { useStorageSummary } from '../api'
import { BackupCapacityCard } from '../components/BackupCapacityCard'
import { PoolFormSheet } from '../components/PoolFormSheet'
import { PoolsSection } from '../components/PoolsSection'
import { StorageSummaryTiles } from '../components/StorageSummaryTiles'
import { StorageWarnings } from '../components/StorageWarnings'
import { TypeBreakdown } from '../components/TypeBreakdown'
import { useCreateParam } from '../hooks/useCreateParam'

/** /storage: capacity summary, warnings, breakdown by type and the pool list. */
export function StoragePage() {
  const { t } = useTranslation('storage')
  const canWrite = usePermission(PERMISSIONS.storageWrite)
  const summary = useStorageSummary()
  const backups = useFeature('backups')
  const [createRequested, clearCreate] = useCreateParam()
  const [sheet, setSheet] = useState<{ open: boolean; pool: StoragePool | null }>({
    open: false,
    pool: null,
  })
  const openCreate = useCallback(() => setSheet({ open: true, pool: null }), [])
  const openEdit = useCallback((pool: StoragePool) => setSheet({ open: true, pool }), [])

  return (
    <>
      <PageHeader
        title={t('storage.title')}
        description={t('storage.description')}
        actions={
          canWrite ? (
            <Button variant="primary" icon={<Plus />} onClick={openCreate}>
              {t('pools.add')}
            </Button>
          ) : null
        }
      />
      <div className="flex flex-col gap-6">
        {summary.data ? <StorageWarnings warnings={summary.data.warnings} /> : null}
        <StorageSummaryTiles
          summary={summary.data}
          loading={summary.isPending}
          error={summary.error}
          onRetry={() => void summary.refetch()}
        />
        <div className="grid gap-4 lg:grid-cols-3">
          <TypeBreakdown
            byType={summary.data?.by_type}
            loading={summary.isPending}
            className={backups ? 'lg:col-span-2' : 'lg:col-span-3'}
          />
          {backups ? (
            <BackupCapacityCard backup={summary.data?.backup} loading={summary.isPending} />
          ) : null}
        </div>
        <PoolsSection canWrite={canWrite} onCreate={openCreate} onEdit={openEdit} />
      </div>
      <PoolFormSheet
        open={sheet.open || (createRequested && canWrite)}
        onOpenChange={(open) => {
          if (!open) clearCreate()
          setSheet((s) => ({ ...s, open }))
        }}
        pool={sheet.pool}
      />
    </>
  )
}
