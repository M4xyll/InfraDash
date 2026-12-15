import { CalendarClock, Plus } from 'lucide-react'
import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { BackupJob, BackupJobListParams, BackupStatus, BackupTarget } from '@/api/types'
import { FilterChips } from '@/components/data/FilterChips'
import { StatusDot } from '@/components/data/StatusDot'
import { useListParams } from '@/components/data/useListParams'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { SectionHeader } from '@/components/ui/SectionHeader'
import { Select } from '@/components/ui/Select'
import { notify } from '@/components/ui/toast'
import { Toolbar, ToolbarGroup } from '@/components/ui/Toolbar'

import { useBackupJobs, useToggleJob } from '../api'
import { JOB_FILTERS, JOBS_SECTION_ID } from '../lib/jobsView'
import { BACKUP_STATUSES } from '../lib/targetTypes'
import { sortTargets } from '../lib/targetSummary'
import { DeleteJobDialog } from './DeleteJobDialog'
import { JobsTable } from './JobsTable'
import { ReportHelperDialog } from './ReportHelperDialog'

const ALL = 'all'

export interface JobsSectionProps {
  targets: readonly BackupTarget[] | undefined
  canWrite: boolean
  onCreate: () => void
  onEdit: (job: BackupJob) => void
}

/** Job list filtered by target and last status (filters live in the URL). */
export function JobsSection({ targets, canWrite, onCreate, onEdit }: JobsSectionProps) {
  const { t } = useTranslation('backups')
  const list = useListParams({ filters: JOB_FILTERS })
  const targetId = list.filters.target_id
  const status = list.filters.status as BackupStatus | undefined
  const params = useMemo<BackupJobListParams>(
    () => ({ target_id: targetId, status, limit: list.limit, offset: list.offset }),
    [targetId, status, list.limit, list.offset],
  )
  const query = useBackupJobs(params)
  const { mutate: toggleJob } = useToggleJob()
  const [dialog, setDialog] = useState<{ kind: 'report' | 'delete' | null; job: BackupJob | null }>(
    { kind: null, job: null },
  )
  const filtered = targetId !== undefined || status !== undefined
  const noTargets = targets !== undefined && targets.length === 0

  const onReport = useCallback((job: BackupJob) => setDialog({ kind: 'report', job }), [])
  const onDelete = useCallback((job: BackupJob) => setDialog({ kind: 'delete', job }), [])
  const onToggle = useCallback(
    (job: BackupJob) =>
      toggleJob(
        { id: job.id, enabled: !job.enabled },
        {
          onSuccess: (saved) =>
            notify.success(
              t(saved.enabled ? 'jobs.resumed' : 'jobs.pausedToast', { name: saved.name }),
            ),
        },
      ),
    [toggleJob, t],
  )

  const targetOptions = useMemo(
    () => [
      { value: ALL, label: t('jobs.allTargets') },
      ...sortTargets(targets ?? []).map((target) => ({ value: target.id, label: target.name })),
    ],
    [targets, t],
  )

  const total = query.data?.total ?? 0
  const empty = filtered ? (
    <EmptyState
      size="compact"
      icon={<CalendarClock />}
      title={t('jobs.empty.filtered')}
      action={
        <Button size="sm" onClick={list.clearFilters}>
          {t('common:filters.clearAll')}
        </Button>
      }
    />
  ) : (
    <EmptyState
      icon={<CalendarClock />}
      title={t('jobs.empty.title')}
      description={noTargets ? t('jobs.empty.needTarget') : t('jobs.empty.description')}
      action={
        canWrite && !noTargets ? (
          <Button variant="primary" icon={<Plus />} onClick={onCreate}>
            {t('jobs.add')}
          </Button>
        ) : undefined
      }
    />
  )

  return (
    <section id={JOBS_SECTION_ID} aria-labelledby="backup-jobs-title" className="scroll-mt-20">
      <SectionHeader
        title={<span id="backup-jobs-title">{t('jobs.title')}</span>}
        description={t('jobs.description')}
        actions={
          canWrite && !noTargets ? (
            <Button size="sm" icon={<Plus />} onClick={onCreate}>
              {t('jobs.add')}
            </Button>
          ) : null
        }
      />
      <Toolbar aria-label={t('jobs.toolbar')}>
        <ToolbarGroup>
          <Select
            value={targetId ?? ALL}
            onValueChange={(v) => list.setFilter('target_id', v === ALL ? null : v)}
            options={targetOptions}
            size="sm"
            className="w-48"
            aria-label={t('jobs.targetFilter')}
          />
          <FilterChips<BackupStatus>
            label={t('jobs.statusFilter')}
            value={status ?? null}
            onChange={(v) => list.setFilter('status', v)}
            options={BACKUP_STATUSES.map((s) => ({
              value: s,
              label: t(`common:status.backup.${s}`),
              icon: <StatusDot kind="backup" status={s} size="sm" />,
            }))}
          />
        </ToolbarGroup>
      </Toolbar>
      <JobsTable
        rows={query.data?.items}
        loading={query.isFetching}
        error={query.error}
        onRetry={() => void query.refetch()}
        canWrite={canWrite}
        clientSort={total <= list.limit}
        onEdit={onEdit}
        onReport={onReport}
        onToggle={onToggle}
        onDelete={onDelete}
        empty={empty}
        pagination={{
          total,
          limit: list.limit,
          offset: list.offset,
          onOffsetChange: list.setOffset,
          onLimitChange: list.setLimit,
        }}
      />
      <ReportHelperDialog
        job={dialog.job}
        open={dialog.kind === 'report'}
        onOpenChange={(open) => setDialog((d) => ({ ...d, kind: open ? 'report' : null }))}
      />
      <DeleteJobDialog
        job={dialog.job}
        open={dialog.kind === 'delete'}
        onOpenChange={(open) => setDialog((d) => ({ ...d, kind: open ? 'delete' : null }))}
      />
    </section>
  )
}
