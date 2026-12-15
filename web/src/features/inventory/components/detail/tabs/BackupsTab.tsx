import { Archive } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { BackupJob } from '@/api/types'
import { DataTable, type DataTableColumn } from '@/components/data/DataTable'
import { StatusBadge } from '@/components/data/StatusBadge'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Bytes } from '@/components/data/Units'
import { Badge } from '@/components/ui/Badge'
import { EmptyState } from '@/components/ui/EmptyState'
import { SectionHeader } from '@/components/ui/SectionHeader'
import { EMPTY_VALUE } from '@/lib/format'

import { useAssetBackupJobs } from '../../../relatedApi'

const STATUS_ORDER: Record<BackupJob['last_status'], number> = {
  failed: 0,
  warning: 1,
  running: 2,
  unknown: 3,
  success: 4,
}

/** Backup jobs protecting the asset, failures first. */
export function BackupsTab({ assetId }: { assetId: string }) {
  const { t } = useTranslation('inventory')
  const jobs = useAssetBackupJobs(assetId, { enabled: true })
  const columns = useMemo<DataTableColumn<BackupJob>[]>(
    () => [
      {
        id: 'status',
        header: t('backups.lastStatus'),
        sortValue: (j) => STATUS_ORDER[j.last_status],
        cell: (j) => <StatusBadge kind="backup" status={j.last_status} />,
      },
      {
        id: 'name',
        header: t('backups.job'),
        sortValue: (j) => j.name.toLowerCase(),
        cell: (j) => (
          <span className="flex flex-col">
            <span className="flex items-center gap-1.5 font-medium text-fg">
              {j.name}
              {j.enabled ? null : <Badge>{t('backups.disabled')}</Badge>}
            </span>
            {j.last_message ? (
              <span className="max-w-[28rem] truncate text-xs text-fg-subtle">
                {j.last_message}
              </span>
            ) : null}
          </span>
        ),
      },
      {
        id: 'target',
        header: t('backups.target'),
        hideBelow: 'md',
        cell: (j) => (
          <Link to="/backups" className="underline-offset-2 hover:text-accent-ink hover:underline">
            {j.target.name}
          </Link>
        ),
      },
      {
        id: 'schedule',
        header: t('backups.schedule'),
        hideBelow: 'lg',
        cell: (j) => (
          <span className="flex flex-col text-xs">
            <span className="font-mono text-fg">{j.schedule || EMPTY_VALUE}</span>
            {j.retention ? <span className="text-fg-subtle">{j.retention}</span> : null}
          </span>
        ),
      },
      {
        id: 'lastRun',
        header: t('backups.lastRun'),
        sortValue: (j) => j.last_run_at,
        cell: (j) => <TimeAgo date={j.last_run_at} fallback={t('common:state.never')} />,
      },
      {
        id: 'size',
        header: t('backups.size'),
        align: 'right',
        hideBelow: 'md',
        sortValue: (j) => j.last_size_bytes,
        cell: (j) => <Bytes value={j.last_size_bytes} />,
      },
    ],
    [t],
  )
  return (
    <section>
      <SectionHeader title={t('backups.title')} description={t('backups.description')} />
      <DataTable<BackupJob>
        caption={t('backups.title')}
        columns={columns}
        rows={jobs.data?.items}
        getRowId={(j) => j.id}
        loading={jobs.isPending}
        error={jobs.error}
        onRetry={() => void jobs.refetch()}
        clientSort
        defaultClientSort="status"
        skeletonRows={3}
        empty={
          <EmptyState
            size="compact"
            icon={<Archive />}
            title={t('backups.emptyTitle')}
            description={t('backups.emptyDescription')}
          />
        }
      />
    </section>
  )
}
