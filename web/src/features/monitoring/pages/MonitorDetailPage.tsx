import { ArrowLeft, CircleAlert, Pencil, SearchX } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'

import { hasStatus } from '@/api/errors'
import type { TimeRange } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import { StatusBadge } from '@/components/data/StatusBadge'
import { TimeRangePicker } from '@/components/data/TimeRangePicker'
import { useTopbarCrumb } from '@/components/layout/crumbStore'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { ErrorState } from '@/components/ui/ErrorState'
import { PageHeader } from '@/components/ui/PageHeader'
import { SectionHeader } from '@/components/ui/SectionHeader'
import { Skeleton } from '@/components/ui/Skeleton'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'
import { parseTimeRange } from '@/lib/timeRange'

import { useMonitor, useMonitorResults, useMonitorUptime } from '../api'
import { CheckNowButton } from '../components/CheckNowButton'
import { DeleteMonitorDialog } from '../components/DeleteMonitorDialog'
import { AvailabilityCard } from '../components/detail/AvailabilityCard'
import { LatencyCard } from '../components/detail/LatencyCard'
import { MonitorConfigCard } from '../components/detail/MonitorConfigCard'
import { MonitorEventsCard } from '../components/detail/MonitorEventsCard'
import { MonitorStats } from '../components/detail/MonitorStats'
import { UptimeHeatmap } from '../components/detail/UptimeHeatmap'
import { MonitorFormSheet } from '../components/form/MonitorFormSheet'
import { MonitorActionsMenu } from '../components/MonitorActionsMenu'
import { MonitorEnabledSwitch } from '../components/MonitorEnabledSwitch'
import { parseId } from '../lib/filters'
import { monitorEndpoint } from '../lib/format'
import { MONITOR_TYPE_ICONS } from '../lib/typeIcons'

/** /monitoring/:id: status, uptime, latency, availability strip and history of one monitor. */
export function MonitorDetailPage() {
  const { t } = useTranslation('monitoring')
  const rawId = useParams().id
  // The id goes into API paths: anything but a UUID is simply "not found".
  const id = parseId(rawId) ?? undefined
  const navigate = useNavigate()
  const [searchParams, setSearchParams] = useSearchParams()
  const range = parseTimeRange(searchParams.get('range'), '24h')
  const setRange = (next: TimeRange) =>
    setSearchParams(
      (prev) => {
        const p = new URLSearchParams(prev)
        if (next === '24h') p.delete('range')
        else p.set('range', next)
        return p
      },
      { replace: true },
    )

  const canWrite = usePermission(PERMISSIONS.monitoringWrite)
  const monitor = useMonitor(id)
  const results = useMonitorResults(id, range)
  const uptime = useMonitorUptime(id)
  const [editOpen, setEditOpen] = useState(false)
  const [deleteOpen, setDeleteOpen] = useState(false)
  useTopbarCrumb(monitor.data?.name)

  if (!id || (monitor.isError && !monitor.data)) {
    return !id || hasStatus(monitor.error, 404) ? (
      <EmptyState
        icon={<SearchX />}
        title={t('detail.notFound')}
        description={t('detail.notFoundHint')}
        action={
          <Button asChild>
            <Link to="/monitoring">
              <ArrowLeft aria-hidden className="size-4" />
              {t('detail.backToList')}
            </Link>
          </Button>
        }
      />
    ) : (
      <ErrorState error={monitor.error} onRetry={() => void monitor.refetch()} />
    )
  }
  if (!monitor.data) return <DetailSkeleton />

  const m = monitor.data
  const TypeIcon = MONITOR_TYPE_ICONS[m.type]
  return (
    <>
      <PageHeader
        title={m.name}
        leading={
          <span className="grid size-10 place-items-center rounded-lg border border-line bg-surface-2 text-fg-muted shadow-highlight">
            <TypeIcon className="size-5" aria-hidden />
          </span>
        }
        meta={<StatusBadge kind="monitor" status={m.status} size="md" />}
        description={
          <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
            <span className="font-mono text-[0.8rem] break-all text-fg-muted">
              {monitorEndpoint(m)}
            </span>
            {m.asset ? (
              <>
                <span aria-hidden className="text-fg-faint">
                  ·
                </span>
                <AssetLink asset={m.asset} />
              </>
            ) : null}
          </span>
        }
        actions={
          <>
            <span className="flex items-center gap-2 text-sm text-fg-muted">
              <MonitorEnabledSwitch monitor={m} size="md" />
              {m.enabled ? t('detail.enabled') : t('detail.paused')}
            </span>
            {canWrite ? (
              <>
                <CheckNowButton monitorId={m.id} monitorName={m.name} />
                <Button icon={<Pencil />} onClick={() => setEditOpen(true)}>
                  {t('actions.edit')}
                </Button>
                <MonitorActionsMenu
                  monitor={m}
                  hideOpen
                  onEdit={() => setEditOpen(true)}
                  onDelete={() => setDeleteOpen(true)}
                />
              </>
            ) : null}
          </>
        }
      />

      <div className="flex flex-col gap-6">
        {m.status === 'down' && m.last_error ? (
          <div
            role="alert"
            className="flex items-start gap-2.5 rounded-lg border border-down/30 bg-down-soft px-4 py-3 text-sm text-fg"
          >
            <CircleAlert className="mt-0.5 size-4 shrink-0 text-down" aria-hidden />
            <div className="min-w-0">
              <p className="font-medium">{t('detail.lastError')}</p>
              <p className="font-mono text-xs break-words text-fg-muted">{m.last_error}</p>
            </div>
          </div>
        ) : null}

        <MonitorStats
          monitor={m}
          results={results.data}
          range={range}
          resultsLoading={results.isPending}
        />

        <section aria-labelledby="performance-heading" className="flex flex-col gap-4">
          <SectionHeader
            className="pb-0"
            title={<span id="performance-heading">{t('detail.performance')}</span>}
            actions={<TimeRangePicker value={range} onChange={setRange} size="sm" />}
          />
          <AvailabilityCard
            results={results.data}
            range={range}
            updatedAt={results.dataUpdatedAt}
            loading={results.isFetching}
            error={results.error}
            onRetry={() => void results.refetch()}
          />
          <UptimeHeatmap
            uptime={uptime.data}
            loading={uptime.isFetching}
            error={uptime.error}
            onRetry={() => void uptime.refetch()}
          />
          <LatencyCard
            results={results.data}
            range={range}
            loading={results.isFetching}
            error={results.error}
            onRetry={() => void results.refetch()}
          />
        </section>

        <div className="grid gap-6 xl:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
          <MonitorEventsCard monitorId={m.id} />
          <MonitorConfigCard monitor={m} />
        </div>
      </div>

      <MonitorFormSheet open={editOpen} onOpenChange={setEditOpen} monitor={m} />
      <DeleteMonitorDialog
        monitor={m}
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
        onDeleted={() => void navigate('/monitoring', { replace: true })}
      />
    </>
  )
}

function DetailSkeleton() {
  return (
    <div aria-hidden className="flex flex-col gap-6">
      <div className="flex items-center gap-3 pb-5">
        <Skeleton className="size-10 rounded-lg" />
        <div className="flex flex-col gap-2">
          <Skeleton className="h-6 w-56" />
          <Skeleton className="h-4 w-72" />
        </div>
      </div>
      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        {[0, 1, 2, 3].map((i) => (
          <Skeleton key={i} className="h-24 rounded-lg" />
        ))}
      </div>
      <Skeleton className="h-36 rounded-lg" />
      <Skeleton className="h-72 rounded-lg" />
    </div>
  )
}
