import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { useOverview } from '@/api/hooks/useOverview'
import type { AssetStatus } from '@/api/types'
import { StatusDot } from '@/components/data/StatusDot'
import { Tooltip } from '@/components/ui/Tooltip'
import { assetVerdict, monitoredOnly } from '@/lib/assetVerdict'
import { cn } from '@/lib/cn'
import { formatNumber } from '@/lib/format'
import { statusTone, TONE_CLASSES } from '@/lib/status'

const ORDER: readonly AssetStatus[] = [
  'down',
  'degraded',
  'maintenance',
  'monitoring_off',
  'unknown',
  'up',
]

/**
 * The fleet strip: a one-glance health bar under the logo, proportional to
 * the number of assets per status (overview query, refreshed live). The
 * headline names the worst non-up status; "all up" only when every monitored
 * asset is. Assets whose monitoring is off are left out of the headline, the
 * count and the bar (monitoredOnly); the tooltip still lists them.
 */
export function FleetStrip({ collapsed }: { collapsed: boolean }) {
  const { t } = useTranslation()
  const { data } = useOverview()
  if (!data) return null
  const allByStatus = data.assets.by_status
  const { counts, total } = monitoredOnly(allByStatus, data.assets.total)
  const byStatus = (s: AssetStatus) => counts[s] ?? 0
  const verdict = assetVerdict(counts, total)
  const worst = verdict.kind === 'notAllUp' ? verdict.worst : null
  const summary = worst
    ? t(`layout:fleet.${worst.status}`, { count: worst.count })
    : verdict.kind === 'empty'
      ? t('layout:fleet.empty')
      : t('layout:fleet.allUp')

  const tooltip = (
    <ul className="flex flex-col gap-1 py-0.5">
      {ORDER.map((s) => (
        <li key={s} className="flex items-center justify-between gap-6">
          <span className="flex items-center gap-1.5">
            <StatusDot status={s} size="sm" pulse={false} />
            {t(`common:status.asset.${s}`)}
          </span>
          <span className="numeric">{formatNumber(allByStatus[s])}</span>
        </li>
      ))}
    </ul>
  )

  if (collapsed) {
    return (
      <Tooltip content={tooltip} side="right">
        <Link
          to="/monitoring"
          aria-label={summary}
          className="mx-auto mt-1 mb-2 flex h-6 w-6 items-center justify-center rounded-sm hover:bg-surface-2"
        >
          <StatusDot status={worst ? worst.status : verdict.kind === 'empty' ? 'unknown' : 'up'} />
        </Link>
      </Tooltip>
    )
  }

  return (
    <Tooltip content={tooltip} side="right">
      <Link
        to="/monitoring"
        className="group mx-3 mb-3 flex flex-col gap-1.5 rounded-md border border-line-subtle bg-surface-1/60 px-2.5 py-2 transition-colors hover:border-line"
      >
        <span className="flex items-baseline justify-between text-2xs">
          <span
            className={cn(
              'font-medium',
              worst ? TONE_CLASSES[statusTone('asset', worst.status)].text : 'text-fg-muted',
            )}
          >
            {summary}
          </span>
          <span className="numeric text-fg-faint">
            {t('layout:fleet.assets', { count: total, formatted: formatNumber(total) })}
          </span>
        </span>
        <span
          className="flex h-1 w-full gap-px overflow-hidden rounded-full bg-surface-3"
          aria-hidden
        >
          {total > 0
            ? ORDER.filter((s) => byStatus(s) > 0).map((s) => (
                <span
                  key={s}
                  className={cn(
                    'h-full transition-[flex-grow] duration-700 ease-out',
                    TONE_CLASSES[statusTone('asset', s)].solid,
                  )}
                  style={{ flexGrow: byStatus(s) }}
                />
              ))
            : null}
        </span>
      </Link>
    </Tooltip>
  )
}
