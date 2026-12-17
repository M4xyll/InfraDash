import { PlugZap, Server, Zap } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { AssetDetail } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { ErrorState } from '@/components/ui/ErrorState'
import { Skeleton } from '@/components/ui/Skeleton'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useEnergySource } from '../api'
import { useLiveEnergySummary } from '../hooks/useLiveEnergySummary'
import { DeleteSourceDialog } from './asset/DeleteSourceDialog'
import { PowerHistoryCard } from './asset/PowerHistoryCard'
import { ServerMonthCard } from './asset/ServerMonthCard'
import { SourceCard } from './asset/SourceCard'
import { SourceFormSheet } from './asset/SourceFormSheet'
import { DailyEnergyCard } from './DailyEnergyCard'

/**
 * "Energy" tab of a server: its power source (configure, test, edit,
 * delete), live and historical power, and what it cost this month. Only
 * servers have sources: VMs and containers draw from their host.
 */
export function AssetEnergyTab({ asset }: { asset: AssetDetail }) {
  const { t } = useTranslation('energy')
  if (asset.kind !== 'server') {
    return (
      <div className="panel">
        <EmptyState
          size="compact"
          icon={<Zap />}
          title={t('assetTab.notServerTitle')}
          description={t('assetTab.notServerDescription')}
          action={
            asset.parent_id ? (
              <Button asChild icon={<Server />}>
                <Link to={`/assets/${asset.parent_id}?tab=energy`}>{t('assetTab.openHost')}</Link>
              </Button>
            ) : undefined
          }
        />
      </div>
    )
  }
  return <ServerEnergy asset={asset} />
}

function ServerEnergy({ asset }: { asset: AssetDetail }) {
  const { t } = useTranslation('energy')
  const canWrite = usePermission(PERMISSIONS.energyWrite)
  const source = useEnergySource(asset.id)
  const { query: summary, data } = useLiveEnergySummary()
  const row = data?.servers.find((s) => s.asset.id === asset.id) ?? null
  const [formOpen, setFormOpen] = useState(false)
  const [deleteOpen, setDeleteOpen] = useState(false)

  const dialogs = (
    <>
      <SourceFormSheet
        open={formOpen}
        onOpenChange={setFormOpen}
        assetId={asset.id}
        assetName={asset.name}
        source={source.data ?? null}
      />
      <DeleteSourceDialog
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
        assetId={asset.id}
        assetName={asset.name}
      />
    </>
  )

  if (source.isError) {
    return (
      <div className="panel">
        <ErrorState error={source.error} onRetry={() => void source.refetch()} size="compact" />
      </div>
    )
  }
  if (source.isPending) {
    return (
      <div className="grid gap-4 lg:grid-cols-5">
        <Skeleton className="h-56 rounded-lg lg:col-span-2" />
        <Skeleton className="h-56 rounded-lg lg:col-span-3" />
      </div>
    )
  }

  const configure = canWrite ? (
    <Button variant="primary" icon={<PlugZap />} onClick={() => setFormOpen(true)}>
      {t('assetTab.configure')}
    </Button>
  ) : (
    <p className="text-xs text-fg-subtle">{t('assetTab.askAdmin')}</p>
  )

  // No source and nothing measured (the summary lists servers with energy
  // this month or last month): only the invitation to configure one.
  if (source.data === null && !summary.isPending && row === null) {
    return (
      <>
        <div className="panel">
          <EmptyState
            icon={<PlugZap />}
            title={t('assetTab.emptyTitle')}
            description={t('assetTab.emptyDescription')}
            action={configure}
          />
        </div>
        {dialogs}
      </>
    )
  }

  return (
    <div className="flex flex-col gap-4">
      <div className="grid gap-4 lg:grid-cols-5">
        {source.data ? (
          <SourceCard
            source={source.data}
            canWrite={canWrite}
            onEdit={() => setFormOpen(true)}
            onDelete={() => setDeleteOpen(true)}
            className="lg:col-span-2"
          />
        ) : (
          <div className="panel lg:col-span-2">
            <EmptyState
              size="compact"
              icon={<PlugZap />}
              title={t('assetTab.noSourceTitle')}
              description={t('assetTab.noSourceDescription')}
              action={configure}
            />
          </div>
        )}
        <ServerMonthCard row={row} loading={summary.isPending} className="lg:col-span-3" />
      </div>
      <PowerHistoryCard assetId={asset.id} />
      <DailyEnergyCard assetId={asset.id} title={t('daily.serverTitle')} />
      {dialogs}
    </div>
  )
}
