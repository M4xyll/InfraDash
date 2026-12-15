import { HardDriveDownload, ListPlus, Plus } from 'lucide-react'
import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'

import type { BackupJob, BackupTarget } from '@/api/types'
import { useRegisterCommands, type PaletteCommand } from '@/components/layout/commandRegistry'
import { Button } from '@/components/ui/Button'
import { PageHeader } from '@/components/ui/PageHeader'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useBackupTargets } from '../api'
import { BackupsSummary } from '../components/BackupsSummary'
import { DeleteTargetDialog } from '../components/DeleteTargetDialog'
import { JobFormSheet, type JobFormTarget } from '../components/JobFormSheet'
import { JobsSection } from '../components/JobsSection'
import { TargetFormSheet } from '../components/TargetFormSheet'
import { TargetsSection } from '../components/TargetsSection'
import { useCreateParam } from '../hooks/useCreateParam'
import { JOBS_SECTION_ID } from '../lib/jobsView'

/** /backups: backup capacity, targets as cards and the job list. */
export function BackupsPage() {
  const { t } = useTranslation('backups')
  const canWrite = usePermission(PERMISSIONS.storageWrite)
  const targets = useBackupTargets()
  const items = targets.data?.items
  const [, setParams] = useSearchParams()
  const [createRequested, clearCreate] = useCreateParam()

  const [targetSheet, setTargetSheet] = useState<{ open: boolean; target: BackupTarget | null }>({
    open: false,
    target: null,
  })
  const [jobSheet, setJobSheet] = useState<{ open: boolean; subject: JobFormTarget }>({
    open: false,
    subject: { mode: 'create' },
  })
  const [deleting, setDeleting] = useState<{ open: boolean; target: BackupTarget | null }>({
    open: false,
    target: null,
  })

  const openCreateTarget = useCallback(() => setTargetSheet({ open: true, target: null }), [])
  const openEditTarget = useCallback(
    (target: BackupTarget) => setTargetSheet({ open: true, target }),
    [],
  )
  const openDeleteTarget = useCallback(
    (target: BackupTarget) => setDeleting({ open: true, target }),
    [],
  )
  const openCreateJob = useCallback(
    (target?: BackupTarget) =>
      setJobSheet({ open: true, subject: { mode: 'create', targetId: target?.id } }),
    [],
  )
  const openEditJob = useCallback(
    (job: BackupJob) => setJobSheet({ open: true, subject: { mode: 'edit', job } }),
    [],
  )

  const setJobTarget = useCallback(
    (targetId: string | null) =>
      setParams(
        (prev) => {
          const next = new URLSearchParams(prev)
          if (targetId) next.set('target_id', targetId)
          else next.delete('target_id')
          next.delete('offset')
          return next
        },
        { replace: true },
      ),
    [setParams],
  )
  const showJobs = useCallback(
    (target: BackupTarget) => {
      setJobTarget(target.id)
      const reduce = window.matchMedia('(prefers-reduced-motion: reduce)').matches
      document
        .getElementById(JOBS_SECTION_ID)
        ?.scrollIntoView({ behavior: reduce ? 'auto' : 'smooth', block: 'start' })
    },
    [setJobTarget],
  )

  useRegisterCommands(
    useMemo<PaletteCommand[]>(
      () =>
        canWrite
          ? [
              {
                id: 'backups.addTarget',
                label: t('targets.add'),
                icon: HardDriveDownload,
                keywords: ['backup', 'pbs', 's3', 'storage box'],
                onSelect: openCreateTarget,
              },
              ...(items && items.length > 0
                ? [
                    {
                      id: 'backups.addJob',
                      label: t('jobs.add'),
                      icon: ListPlus,
                      keywords: ['backup', 'job', 'schedule'],
                      onSelect: () => openCreateJob(),
                    },
                  ]
                : []),
            ]
          : [],
      [canWrite, items, t, openCreateTarget, openCreateJob],
    ),
  )

  return (
    <>
      <PageHeader
        title={t('backups.title')}
        description={t('backups.description')}
        actions={
          canWrite ? (
            <Button variant="primary" icon={<Plus />} onClick={openCreateTarget}>
              {t('targets.add')}
            </Button>
          ) : null
        }
      />
      <div className="flex flex-col gap-8">
        <BackupsSummary targets={items} loading={targets.isPending} />
        <TargetsSection
          targets={items}
          loading={targets.isFetching}
          error={targets.error}
          onRetry={() => void targets.refetch()}
          canWrite={canWrite}
          onCreate={openCreateTarget}
          onShowJobs={showJobs}
          onEdit={openEditTarget}
          onAddJob={openCreateJob}
          onDelete={openDeleteTarget}
        />
        <JobsSection
          targets={items}
          canWrite={canWrite}
          onCreate={() => openCreateJob()}
          onEdit={openEditJob}
        />
      </div>

      <TargetFormSheet
        open={targetSheet.open || (createRequested && canWrite)}
        onOpenChange={(open) => {
          if (!open) clearCreate()
          setTargetSheet((s) => ({ ...s, open }))
        }}
        target={targetSheet.target}
      />
      <JobFormSheet
        open={jobSheet.open}
        onOpenChange={(open) => setJobSheet((s) => ({ ...s, open }))}
        subject={jobSheet.subject}
        targets={items ?? []}
      />
      <DeleteTargetDialog
        target={deleting.target}
        open={deleting.open}
        onOpenChange={(open) => setDeleting((d) => ({ ...d, open }))}
        onDeleted={(target) => {
          // Its jobs are gone: drop a job filter that pointed at it.
          setParams(
            (prev) => {
              if (prev.get('target_id') !== target.id) return prev
              const next = new URLSearchParams(prev)
              next.delete('target_id')
              return next
            },
            { replace: true },
          )
        }}
      />
    </>
  )
}
