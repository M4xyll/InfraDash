import { useTranslation } from 'react-i18next'

import type { Overview } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import { AssetIcon } from '@/components/data/AssetIcon'
import { Bitrate } from '@/components/data/Units'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

type Consumer = Overview['bandwidth']['top'][number]

const MAX_ROWS = 5

/**
 * Busiest assets right now. Each bar is the asset's share of the busiest one,
 * split into inbound and outbound with the chart's series colours.
 */
export function TopConsumers({ top }: { top: readonly Consumer[] }) {
  const { t } = useTranslation('dashboard')
  const linkable = usePermission(PERMISSIONS.assetsRead)
  const rows = top.slice(0, MAX_ROWS)
  const max = Math.max(1, ...rows.map((r) => r.rx_bps + r.tx_bps))

  return (
    <div className="flex min-w-0 flex-col gap-3">
      <h4 className="text-xs font-medium text-fg-subtle">{t('bandwidth.top.title')}</h4>
      {rows.length === 0 ? (
        <p className="text-sm text-fg-faint">{t('bandwidth.top.empty')}</p>
      ) : (
        <ol className="flex flex-col gap-3">
          {rows.map((r) => {
            const total = r.rx_bps + r.tx_bps
            return (
              <li key={r.asset.id} className="flex min-w-0 flex-col gap-1.5">
                <div className="flex min-w-0 items-baseline justify-between gap-2 text-sm">
                  {linkable ? (
                    <AssetLink asset={r.asset} className="min-w-0" />
                  ) : (
                    <span className="flex min-w-0 items-center gap-1.5 text-fg">
                      <AssetIcon
                        kind={r.asset.kind}
                        size="sm"
                        className="shrink-0 text-fg-subtle"
                      />
                      <span className="truncate font-medium">{r.asset.name}</span>
                    </span>
                  )}
                  <Bitrate bps={total} className="shrink-0 text-xs text-fg-muted" />
                </div>
                <div
                  role="img"
                  aria-label={t('bandwidth.top.bar', { name: r.asset.name })}
                  className="flex h-1.5 w-full gap-[2px] overflow-hidden rounded-full bg-surface-3"
                >
                  <span
                    className="h-full rounded-l-full bg-chart-1 transition-[width] duration-500 ease-out"
                    style={{ width: `${(r.rx_bps / max) * 100}%` }}
                  />
                  <span
                    className="h-full rounded-r-full bg-chart-2 transition-[width] duration-500 ease-out"
                    style={{ width: `${(r.tx_bps / max) * 100}%` }}
                  />
                </div>
                <span className="sr-only">
                  {t('rates.in')} <Bitrate bps={r.rx_bps} />, {t('rates.out')}{' '}
                  <Bitrate bps={r.tx_bps} />
                </span>
              </li>
            )
          })}
        </ol>
      )}
    </div>
  )
}
