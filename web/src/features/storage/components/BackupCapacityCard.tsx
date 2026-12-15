import { ArrowRight, ArchiveRestore } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { StorageSummary } from '@/api/types'
import { Bytes } from '@/components/data/Units'
import { UsageBar } from '@/components/data/UsageBar'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { Skeleton } from '@/components/ui/Skeleton'

/** Backup capacity at a glance, linking to /backups. */
export function BackupCapacityCard({
  backup,
  loading,
  className,
}: {
  backup: StorageSummary['backup'] | undefined
  loading: boolean
  className?: string
}) {
  const { t } = useTranslation('storage')
  return (
    <Card className={className}>
      <CardHeader
        icon={<ArchiveRestore />}
        title={t('backup.title')}
        description={backup ? t('backup.targets', { count: backup.targets }) : undefined}
        actions={
          <Link
            to="/backups"
            className="inline-flex items-center gap-1 rounded-xs text-xs font-medium text-accent-ink hover:underline"
          >
            {t('backup.open')}
            <ArrowRight aria-hidden className="size-3.5" />
          </Link>
        }
      />
      <CardBody className="flex flex-col gap-4">
        {loading && !backup ? (
          <Skeleton className="h-16 w-full" />
        ) : backup && backup.targets > 0 ? (
          <>
            <UsageBar
              used={backup.used_bytes}
              total={backup.total_bytes}
              label={t('backup.used')}
            />
            <dl className="grid grid-cols-2 gap-3 text-sm">
              <div>
                <dt className="text-xs text-fg-subtle">{t('backup.free')}</dt>
                <dd className="text-lg font-display">
                  <Bytes value={backup.free_bytes} />
                </dd>
              </div>
              <div>
                <dt className="text-xs text-fg-subtle">{t('backup.total')}</dt>
                <dd className="text-lg font-display">
                  <Bytes value={backup.total_bytes} />
                </dd>
              </div>
            </dl>
          </>
        ) : (
          <p className="text-sm text-fg-subtle">{t('backup.none')}</p>
        )}
      </CardBody>
    </Card>
  )
}
