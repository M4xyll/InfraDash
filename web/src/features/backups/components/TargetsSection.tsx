import { HardDriveDownload, Plus } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { BackupTarget } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { ErrorState } from '@/components/ui/ErrorState'
import { SectionHeader } from '@/components/ui/SectionHeader'
import { Skeleton } from '@/components/ui/Skeleton'

import { sortTargets } from '../lib/targetSummary'
import { TargetCard } from './TargetCard'

export interface TargetsSectionProps {
  targets: readonly BackupTarget[] | undefined
  loading: boolean
  error: unknown
  onRetry: () => void
  canWrite: boolean
  onCreate: () => void
  onShowJobs: (target: BackupTarget) => void
  onEdit: (target: BackupTarget) => void
  onAddJob: (target: BackupTarget) => void
  onDelete: (target: BackupTarget) => void
}

const GRID = 'grid gap-4 sm:grid-cols-2 xl:grid-cols-3'

/** Backup destinations as cards. */
export function TargetsSection({
  targets,
  loading,
  error,
  onRetry,
  canWrite,
  onCreate,
  ...cardActions
}: TargetsSectionProps) {
  const { t } = useTranslation('backups')
  const sorted = useMemo(() => (targets ? sortTargets(targets) : undefined), [targets])

  let body
  if (error && !sorted) {
    body = <ErrorState error={error} onRetry={onRetry} className="panel" />
  } else if (!sorted) {
    body = (
      <div className={GRID} aria-busy={loading || undefined}>
        {Array.from({ length: 3 }, (_, i) => (
          <Skeleton key={i} className="h-60 rounded-lg" />
        ))}
      </div>
    )
  } else if (sorted.length === 0) {
    body = (
      <div className="panel">
        <EmptyState
          icon={<HardDriveDownload />}
          title={t('targets.empty.title')}
          description={t('targets.empty.description')}
          action={
            canWrite ? (
              <Button variant="primary" icon={<Plus />} onClick={onCreate}>
                {t('targets.add')}
              </Button>
            ) : undefined
          }
        />
      </div>
    )
  } else {
    body = (
      <ul className={GRID}>
        {sorted.map((target) => (
          <li key={target.id} className="flex min-w-0 [&>*]:flex-1">
            <TargetCard target={target} canWrite={canWrite} {...cardActions} />
          </li>
        ))}
      </ul>
    )
  }

  return (
    <section aria-labelledby="backup-targets-title">
      <SectionHeader
        title={<span id="backup-targets-title">{t('targets.title')}</span>}
        description={t('targets.description')}
      />
      {body}
    </section>
  )
}
