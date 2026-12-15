import { CircleHelp, Database, HardDrive, Layers, PackageOpen, Scale } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { StorageSummary } from '@/api/types'
import { StatTile } from '@/components/data/StatTile'
import { Bytes, Percent } from '@/components/data/Units'
import { ErrorState } from '@/components/ui/ErrorState'
import { Tooltip } from '@/components/ui/Tooltip'
import { formatPercent } from '@/lib/format'
import { usageTone } from '@/lib/status'

export interface StorageSummaryTilesProps {
  summary: StorageSummary | undefined
  loading: boolean
  error: unknown
  onRetry: () => void
}

/** Total, used, free, allocated and overcommit across every pool. */
export function StorageSummaryTiles({
  summary,
  loading,
  error,
  onRetry,
}: StorageSummaryTilesProps) {
  const { t } = useTranslation('storage')
  if (error && !summary) {
    return (
      <div className="panel">
        <ErrorState error={error} onRetry={onRetry} size="compact" />
      </div>
    )
  }
  const overcommit = summary?.overcommit_pct ?? null
  return (
    <section
      aria-label={t('summary.label')}
      className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-5"
    >
      <StatTile
        label={t('summary.total')}
        icon={<Database />}
        loading={loading}
        value={<Bytes value={summary?.total_bytes} />}
        hint={summary ? t('summary.pools', { count: summary.pools }) : null}
      />
      <StatTile
        label={t('summary.used')}
        icon={<HardDrive />}
        tone={summary && summary.usage_pct >= 80 ? usageTone(summary.usage_pct) : 'neutral'}
        loading={loading}
        value={<Bytes value={summary?.used_bytes} />}
        hint={summary ? t('summary.usedHint', { pct: formatPercent(summary.usage_pct) }) : null}
      />
      <StatTile
        label={t('summary.free')}
        icon={<PackageOpen />}
        loading={loading}
        value={<Bytes value={summary?.free_bytes} />}
        hint={t('summary.freeHint')}
      />
      <StatTile
        label={t('summary.allocated')}
        icon={<Layers />}
        loading={loading}
        value={<Bytes value={summary?.allocated_bytes} />}
        hint={t('summary.allocatedHint')}
      />
      <StatTile
        label={
          <span className="inline-flex items-center gap-1">
            {t('summary.overcommit')}
            <Tooltip content={t('summary.overcommitHelp')} className="max-w-72">
              <button
                type="button"
                aria-label={t('summary.overcommitHelpLabel')}
                className="grid size-4 place-items-center rounded-full text-fg-faint transition-colors hover:text-fg"
              >
                <CircleHelp aria-hidden className="size-3.5" />
              </button>
            </Tooltip>
          </span>
        }
        icon={<Scale />}
        tone={overcommit !== null && overcommit > 100 ? 'degraded' : 'neutral'}
        loading={loading}
        value={<Percent value={overcommit} decimals={0} />}
        hint={
          overcommit === null
            ? null
            : overcommit > 100
              ? t('summary.overcommitted')
              : t('summary.withinCapacity')
        }
        className="col-span-2 md:col-span-1"
      />
    </section>
  )
}
