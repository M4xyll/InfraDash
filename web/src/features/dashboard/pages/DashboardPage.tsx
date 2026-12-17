import { useTranslation } from 'react-i18next'

import { useOverview } from '@/api/hooks/useOverview'
import { Card } from '@/components/ui/Card'
import { ErrorState } from '@/components/ui/ErrorState'
import { useDocumentTitle } from '@/lib/hooks/useDocumentTitle'
import { useFeatures } from '@/lib/hooks/useFeatures'

import { BandwidthPanel } from '../components/BandwidthPanel'
import { CapacityPanel } from '../components/CapacityPanel'
import { CompositionPanel } from '../components/CompositionPanel'
import { DashboardHeader } from '../components/DashboardHeader'
import { DdosPanel } from '../components/DdosPanel'
import { KpiRow } from '../components/KpiRow'
import { ProblemsPanel } from '../components/ProblemsPanel'
import { QuickActions } from '../components/QuickActions'
import { RecentEventsPanel } from '../components/RecentEventsPanel'
import { useFleetSummary } from '../hooks/useFleetSummary'
import { useQuickActions } from '../hooks/useQuickActions'

/**
 * The home page: health, traffic and capacity at a glance. Everything comes
 * from GET /overview (refreshed by realtime status/ddos events and every
 * 30 s) plus the live bandwidth stream.
 */
export function DashboardPage() {
  const { t } = useTranslation('dashboard')
  useDocumentTitle(t('dashboard.title'))
  const overview = useOverview()
  const data = overview.data
  const fleet = useFleetSummary(data)
  const staleSince = data && overview.isError ? overview.dataUpdatedAt : null
  const quickActions = useQuickActions()
  const ddos = useFeatures().enabled('ddos')

  return (
    <div className="flex flex-col gap-5 lg:gap-6">
      <DashboardHeader
        overview={data}
        fleet={fleet}
        updatedAt={overview.dataUpdatedAt}
        staleSince={staleSince}
        loading={overview.isPending}
      />
      {overview.error && !data ? (
        <Card>
          <ErrorState
            error={overview.error}
            onRetry={() => void overview.refetch()}
            retrying={overview.isFetching}
          />
        </Card>
      ) : (
        <>
          <KpiRow overview={data} fleet={fleet} />
          <div className="grid gap-4 lg:gap-5 xl:grid-cols-12">
            <ProblemsPanel problems={data?.problems} fleet={fleet} className="xl:col-span-5" />
            <BandwidthPanel overview={data} className="xl:col-span-7" />
          </div>
          <div
            className={
              ddos
                ? 'grid gap-4 md:grid-cols-2 lg:gap-5 xl:grid-cols-3'
                : 'grid gap-4 md:grid-cols-2 lg:gap-5'
            }
          >
            <CompositionPanel overview={data} />
            <CapacityPanel overview={data} />
            {ddos ? <DdosPanel overview={data} className="md:col-span-2 xl:col-span-1" /> : null}
          </div>
          <div className="grid gap-4 lg:gap-5 xl:grid-cols-12">
            <RecentEventsPanel
              events={data?.recent_events}
              className={quickActions.length > 0 ? 'xl:col-span-8' : 'xl:col-span-12'}
            />
            {quickActions.length > 0 ? (
              <QuickActions actions={quickActions} className="xl:col-span-4 xl:self-start" />
            ) : null}
          </div>
        </>
      )}
    </div>
  )
}
