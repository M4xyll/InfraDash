import { History, Plus } from 'lucide-react'
import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useSearchParams } from 'react-router'

import type { Monitor, MonitorListParams } from '@/api/types'
import { Can } from '@/components/auth/Can'
import { useListParams } from '@/components/data/useListParams'
import { useRegisterCommands, type PaletteCommand } from '@/components/layout/commandRegistry'
import { Button } from '@/components/ui/Button'
import { PageHeader } from '@/components/ui/PageHeader'
import { SectionHeader } from '@/components/ui/SectionHeader'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useMonitorList } from '../api'
import { DeleteMonitorDialog } from '../components/DeleteMonitorDialog'
import { MonitorFormSheet } from '../components/form/MonitorFormSheet'
import { MonitorFilters } from '../components/list/MonitorFilters'
import { MonitorsTable } from '../components/list/MonitorsTable'
import { ProblemsCard } from '../components/list/ProblemsCard'
import { StatusSummaryCards } from '../components/list/StatusSummaryCards'
import { parseId, parseMonitorStatus, parseMonitorType } from '../lib/filters'
import { useStatusSummary } from '../statusApi'

const FILTERS = ['status', 'type', 'asset_id'] as const

/** /monitoring: fleet health, problems and the monitors table. */
export function MonitorsPage() {
  const { t } = useTranslation('monitoring')
  const navigate = useNavigate()
  const canWrite = usePermission(PERMISSIONS.monitoringWrite)
  const list = useListParams<(typeof FILTERS)[number]>({ filters: FILTERS })
  const status = parseMonitorStatus(list.filters.status)
  const type = parseMonitorType(list.filters.type)
  const assetId = parseId(list.filters.asset_id)
  const params: MonitorListParams = {
    q: list.q || undefined,
    status: status ?? undefined,
    type: type ?? undefined,
    asset_id: assetId ?? undefined,
    limit: list.limit,
    offset: list.offset,
  }
  const monitors = useMonitorList(params)
  const summary = useStatusSummary()

  const [searchParams, setSearchParams] = useSearchParams()
  const createOpen = canWrite && searchParams.get('create') === '1'
  const setCreateOpen = useCallback(
    (open: boolean) =>
      setSearchParams((prev) => {
        const next = new URLSearchParams(prev)
        if (open) next.set('create', '1')
        else next.delete('create')
        return next
      }),
    [setSearchParams],
  )
  // The edited monitor outlives `open` so the sheet keeps its title while closing.
  const [editing, setEditing] = useState<Monitor | null>(null)
  const [editOpen, setEditOpen] = useState(false)
  const startEdit = useCallback((monitor: Monitor) => {
    setEditing(monitor)
    setEditOpen(true)
  }, [])
  const [deleting, setDeleting] = useState<Monitor | null>(null)
  const [deleteOpen, setDeleteOpen] = useState(false)
  const startDelete = useCallback((monitor: Monitor) => {
    setDeleting(monitor)
    setDeleteOpen(true)
  }, [])

  useRegisterCommands(
    useMemo<PaletteCommand[]>(
      () =>
        canWrite
          ? [
              {
                id: 'monitoring.add',
                label: t('actions.add'),
                icon: Plus,
                onSelect: () => setCreateOpen(true),
              },
            ]
          : [],
      [canWrite, t, setCreateOpen],
    ),
  )

  return (
    <>
      <PageHeader
        title={t('monitors.title')}
        description={t('monitors.description')}
        actions={
          <>
            <Button asChild>
              <Link to="/monitoring/events">
                <History aria-hidden />
                {t('events.title')}
              </Link>
            </Button>
            <Can perm={PERMISSIONS.monitoringWrite}>
              <Button variant="primary" icon={<Plus />} onClick={() => setCreateOpen(true)}>
                {t('actions.add')}
              </Button>
            </Can>
          </>
        }
      />

      <div className="flex flex-col gap-6">
        <StatusSummaryCards
          summary={summary.data}
          loading={summary.isPending}
          monitorStatus={status}
          onMonitorStatusChange={(s) => list.setFilter('status', s)}
        />
        <ProblemsCard
          problems={summary.data?.problems}
          loading={summary.isPending}
          error={summary.error}
          onRetry={() => void summary.refetch()}
        />

        <section aria-labelledby="monitors-heading">
          <SectionHeader title={<span id="monitors-heading">{t('monitors.listTitle')}</span>} />
          <MonitorFilters
            values={{ q: list.q, status, type, assetId }}
            counts={summary.data?.monitors}
            onSearch={list.setQ}
            onStatus={(s) => list.setFilter('status', s)}
            onType={(v) => list.setFilter('type', v)}
            onAsset={(id) => list.setFilter('asset_id', id)}
          />
          <MonitorsTable
            query={monitors}
            list={list}
            canWrite={canWrite}
            onCreate={() => setCreateOpen(true)}
            onEdit={startEdit}
            onDelete={startDelete}
            onOpen={(m) => void navigate(`/monitoring/${m.id}`)}
          />
        </section>
      </div>

      <MonitorFormSheet open={createOpen} onOpenChange={setCreateOpen} />
      <MonitorFormSheet open={editOpen} onOpenChange={setEditOpen} monitor={editing} />
      <DeleteMonitorDialog monitor={deleting} open={deleteOpen} onOpenChange={setDeleteOpen} />
    </>
  )
}
