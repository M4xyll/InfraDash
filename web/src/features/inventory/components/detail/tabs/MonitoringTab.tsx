import { useTranslation } from 'react-i18next'

import type { Asset } from '@/api/types'
import { SectionHeader } from '@/components/ui/SectionHeader'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useAssetMonitors, useAssetStatusEvents } from '../../../relatedApi'
import { AutomaticStatusCard } from '../monitoring/AutomaticStatusCard'
import { MaintenanceWindows } from '../monitoring/MaintenanceWindows'
import { MonitorsTable } from '../monitoring/MonitorsTable'
import { QuickMonitorForm } from '../monitoring/QuickMonitorForm'
import { StatusEventsList } from '../monitoring/StatusEventsList'

/** Monitors of the asset, a quick "add monitor" form and the status history. */
export function MonitoringTab({
  asset,
}: {
  asset: Pick<
    Asset,
    | 'id'
    | 'name'
    | 'primary_ip'
    | 'hostname'
    | 'status'
    | 'status_reason'
    | 'status_changed_at'
    | 'monitoring'
    | 'source'
    | 'discovered_state'
    | 'agent'
  >
}) {
  const { t } = useTranslation('inventory')
  const canWrite = usePermission(PERMISSIONS.monitoringWrite)
  const monitors = useAssetMonitors(asset.id, { enabled: true })
  const events = useAssetStatusEvents(asset.id, { enabled: true })
  return (
    // The table needs the full width until 2xl; the form and history sit side by side below it.
    <div className="grid grid-cols-1 gap-4 2xl:grid-cols-3">
      <section className="min-w-0 2xl:col-span-2">
        <SectionHeader title={t('monitoring.monitors')} description={t('monitoring.description')} />
        <MonitorsTable
          monitors={monitors.data?.items}
          loading={monitors.isPending}
          error={monitors.error}
          onRetry={() => void monitors.refetch()}
        />
      </section>
      <div className="grid min-w-0 grid-cols-1 items-start gap-4 lg:grid-cols-2 2xl:flex 2xl:flex-col">
        <AutomaticStatusCard asset={asset} />
        {canWrite ? <QuickMonitorForm asset={asset} /> : null}
        <StatusEventsList
          events={events.data?.items}
          loading={events.isPending}
          error={events.error}
          onRetry={() => void events.refetch()}
        />
      </div>
      <section className="min-w-0 2xl:col-span-3">
        <MaintenanceWindows assetId={asset.id} />
      </section>
    </div>
  )
}
