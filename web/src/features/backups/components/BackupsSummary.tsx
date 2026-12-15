import { CircleAlert, HardDrive, ListChecks, PieChart } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { BackupTarget } from '@/api/types'
import { StatTile } from '@/components/data/StatTile'
import { Bytes } from '@/components/data/Units'
import { EMPTY_VALUE, formatBytes, formatPercent } from '@/lib/format'
import { usageTone } from '@/lib/status'

import { summarizeTargets } from '../lib/targetSummary'

export interface BackupsSummaryProps {
  targets: readonly BackupTarget[] | undefined
  loading: boolean
}

/** Headline figures of the backup estate, computed from the target list. */
export function BackupsSummary({ targets, loading }: BackupsSummaryProps) {
  const { t } = useTranslation('backups')
  const totals = useMemo(() => summarizeTargets(targets ?? []), [targets])
  const busy = loading && !targets

  return (
    <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
      <StatTile
        label={t('summary.capacity')}
        icon={<HardDrive />}
        loading={busy}
        value={<Bytes value={totals.totalBytes} />}
        hint={t('summary.targets', { count: totals.targets })}
      />
      <StatTile
        label={t('summary.used')}
        icon={<PieChart />}
        loading={busy}
        // Only colour the tile once usage needs attention; below that it is just a number.
        tone={
          totals.usagePct !== null && totals.usagePct >= 80 ? usageTone(totals.usagePct) : 'neutral'
        }
        value={
          totals.usagePct === null ? EMPTY_VALUE : formatPercent(totals.usagePct, { decimals: 0 })
        }
        hint={
          totals.targetsAboveThreshold > 0
            ? t('summary.aboveThreshold', { count: totals.targetsAboveThreshold })
            : t('summary.usedOf', { value: formatBytes(totals.usedBytes) })
        }
      />
      <StatTile
        label={t('summary.free')}
        icon={<HardDrive />}
        loading={busy}
        value={<Bytes value={totals.freeBytes} />}
        hint={
          totals.measured < totals.targets
            ? t('summary.unmeasured', { count: totals.targets - totals.measured })
            : t('summary.allMeasured')
        }
      />
      <StatTile
        label={t('summary.failing')}
        icon={totals.failedJobs > 0 ? <CircleAlert /> : <ListChecks />}
        loading={busy}
        tone={totals.failedJobs > 0 ? 'down' : totals.jobs > 0 ? 'up' : 'neutral'}
        value={totals.failedJobs}
        hint={t('summary.ofJobs', { count: totals.jobs })}
      />
    </div>
  )
}
