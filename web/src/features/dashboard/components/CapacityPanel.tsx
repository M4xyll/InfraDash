import { DatabaseBackup, Gauge, HardDrive, Network } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { usePublicSettings } from '@/api/hooks/usePublicSettings'
import type { Overview } from '@/api/types'
import { UsageBar } from '@/components/data/UsageBar'
import { Badge } from '@/components/ui/Badge'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { Skeleton } from '@/components/ui/Skeleton'
import { formatNumber } from '@/lib/format'
import { useFeatures } from '@/lib/hooks/useFeatures'
import { PERMISSIONS } from '@/lib/permissions'

import { useLinkIf } from '../hooks/useLinkIf'
import { parseCount } from '../lib/capacity'
import { CapacitySection } from './CapacitySection'

const DEFAULT_STORAGE_WARN = 85
const formatCount = (v: number | null | undefined) => formatNumber(v)

/** Storage, backup (while the module is on) and IPv4 usage against their totals. */
export function CapacityPanel({
  overview: o,
  className,
}: {
  overview: Overview | undefined
  className?: string
}) {
  const { t } = useTranslation('dashboard')
  const { data: settings } = usePublicSettings()
  const backups = useFeatures().enabled('backups')
  const warn = settings?.['alerts.storage_warn_pct'] ?? DEFAULT_STORAGE_WARN
  const links = {
    storage: useLinkIf(PERMISSIONS.storageRead, '/storage'),
    backups: useLinkIf(PERMISSIONS.storageRead, '/backups'),
    ipam: useLinkIf(PERMISSIONS.ipamRead, '/ipam'),
  }
  const ipSize = parseCount(o?.ipam.v4_size)
  const ipFree = parseCount(o?.ipam.v4_free)

  return (
    <Card className={className}>
      <CardHeader
        icon={<Gauge />}
        title={t('capacity.title')}
        description={t('capacity.description')}
      />
      <CardBody className="flex flex-col gap-6">
        {!o ? (
          (backups ? [0, 1, 2] : [0, 1]).map((i) => (
            <div key={i} className="flex flex-col gap-2.5" aria-busy>
              <Skeleton className="h-4 w-24" />
              <Skeleton className="h-2 w-full rounded-full" />
            </div>
          ))
        ) : (
          <>
            <CapacitySection icon={<HardDrive />} title={t('capacity.storage')} to={links.storage}>
              {o.storage.total_bytes > 0 ? (
                <UsageBar
                  used={o.storage.used_bytes}
                  total={o.storage.total_bytes}
                  allocated={o.storage.allocated_bytes > 0 ? o.storage.allocated_bytes : null}
                  warnAt={warn}
                  label={t('capacity.storageUsed')}
                />
              ) : (
                <p className="text-sm text-fg-faint">{t('capacity.noStorage')}</p>
              )}
            </CapacitySection>
            {backups ? (
              <CapacitySection
                icon={<DatabaseBackup />}
                title={t('capacity.backup')}
                to={links.backups}
                meta={
                  <>
                    <span>{t('capacity.targets', { count: o.backup.targets })}</span>
                    {o.backup.failed_jobs > 0 ? (
                      <Badge tone="down" dot>
                        {t('capacity.failedJobs', { count: o.backup.failed_jobs })}
                      </Badge>
                    ) : null}
                  </>
                }
              >
                {o.backup.total_bytes > 0 ? (
                  <UsageBar
                    used={o.backup.used_bytes}
                    total={o.backup.total_bytes}
                    warnAt={warn}
                    label={t('capacity.backupUsed')}
                  />
                ) : (
                  <p className="text-sm text-fg-faint">{t('capacity.noBackup')}</p>
                )}
              </CapacitySection>
            ) : null}
            <CapacitySection
              icon={<Network />}
              title={t('capacity.ipam')}
              to={links.ipam}
              meta={<span>{t('capacity.subnets', { count: o.ipam.subnets })}</span>}
            >
              {ipSize ? (
                <>
                  <UsageBar
                    used={o.ipam.v4_used}
                    total={ipSize}
                    format={formatCount}
                    label={t('capacity.ipamUsed')}
                  />
                  {ipFree !== null ? (
                    <p className="text-2xs text-fg-subtle">
                      {t('capacity.ipFree', { count: ipFree, formatted: formatNumber(ipFree) })}
                    </p>
                  ) : null}
                </>
              ) : (
                <p className="text-sm text-fg-faint">{t('capacity.noIpam')}</p>
              )}
            </CapacitySection>
          </>
        )}
      </CardBody>
    </Card>
  )
}
