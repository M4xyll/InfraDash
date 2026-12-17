import { DatabaseBackup, HardDrive, Network } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { Overview } from '@/api/types'
import { parseCount } from '@/features/dashboard/lib/capacity'
import { formatBytes, formatNumber } from '@/lib/format'

import { TvMeter } from './TvMeter'

const IPAM_WARN = 80

/** IPv4, storage and backup usage (while the module is on), side by side. */
export function CapacityBars({
  overview: o,
  storageWarn,
  backups = true,
}: {
  overview: Overview
  storageWarn: number
  backups?: boolean
}) {
  const { t } = useTranslation('tv')
  const ipSize = parseCount(o.ipam.v4_size)
  return (
    <div
      className={
        backups
          ? 'grid grid-cols-[minmax(0,1fr)] gap-[1.25rem] md:grid-cols-3'
          : 'grid grid-cols-[minmax(0,1fr)] gap-[1.25rem] md:grid-cols-2'
      }
    >
      <TvMeter
        icon={<Network aria-hidden />}
        label={t('capacity.ipam')}
        pct={ipSize ? o.ipam.utilization_pct : null}
        warnAt={IPAM_WARN}
        detail={
          ipSize
            ? t('capacity.ofAddresses', {
                used: formatNumber(o.ipam.v4_used),
                total: formatNumber(ipSize),
              })
            : t('capacity.none')
        }
      />
      <TvMeter
        icon={<HardDrive aria-hidden />}
        label={t('capacity.storage')}
        pct={o.storage.total_bytes > 0 ? o.storage.usage_pct : null}
        warnAt={storageWarn}
        detail={
          o.storage.total_bytes > 0
            ? t('capacity.of', {
                used: formatBytes(o.storage.used_bytes),
                total: formatBytes(o.storage.total_bytes),
              })
            : t('capacity.none')
        }
      />
      {backups ? (
        <TvMeter
          icon={<DatabaseBackup aria-hidden />}
          label={t('capacity.backup')}
          pct={o.backup.total_bytes > 0 ? o.backup.usage_pct : null}
          warnAt={storageWarn}
          detail={
            o.backup.total_bytes > 0
              ? t('capacity.of', {
                  used: formatBytes(o.backup.used_bytes),
                  total: formatBytes(o.backup.total_bytes),
                })
              : t('capacity.none')
          }
          alert={
            o.backup.failed_jobs > 0 ? t('capacity.failed', { count: o.backup.failed_jobs }) : null
          }
        />
      ) : null}
    </div>
  )
}
