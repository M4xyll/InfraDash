import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { EnergyServer } from '@/api/types'
import { AssetIcon } from '@/components/data/AssetIcon'
import { DataTable, type DataTableColumn } from '@/components/data/DataTable'
import { Badge } from '@/components/ui/Badge'
import { EMPTY_VALUE, formatPercent } from '@/lib/format'

import { formatMoney, formatPrice } from '../../lib/money'
import { EnergyStatusBadge } from '../EnergyStatusBadge'
import { MoneyLines } from '../MoneyLines'
import { Energy, Power } from '../Quantity'
import { SourceTypeLabel } from '../SourceTypeLabel'

/** First amount of a list, for sorting (currencies are never mixed in one number). */
const firstAmount = (list: EnergyServer['month_to_date_cost']) => list[0]?.amount ?? null

/** Servers of the summary: source, live draw, this month and forecast. */
export function ServersTable({
  servers,
  loading,
  error,
  onRetry,
}: {
  servers: readonly EnergyServer[] | undefined
  loading: boolean
  error: unknown
  onRetry: () => void
}) {
  const { t } = useTranslation('energy')
  const columns = useMemo<DataTableColumn<EnergyServer>[]>(
    () => [
      {
        id: 'name',
        header: t('servers.name'),
        sortValue: (s) => s.asset.name.toLowerCase(),
        cell: (s) => (
          <Link
            to={`/assets/${s.asset.id}?tab=energy`}
            className="group inline-flex max-w-full min-w-0 items-center gap-1.5 rounded-xs text-fg hover:text-accent-ink"
          >
            <AssetIcon kind={s.asset.kind} size="sm" className="text-fg-subtle" />
            <span className="truncate font-medium underline-offset-2 group-hover:underline">
              {s.asset.name}
            </span>
          </Link>
        ),
      },
      {
        id: 'location',
        header: t('servers.location'),
        hideBelow: 'xl',
        sortValue: (s) => s.location?.name.toLowerCase() ?? null,
        cell: (s) =>
          s.location ? (
            <span className="text-fg-muted">{s.location.name}</span>
          ) : (
            <span className="text-fg-faint">{EMPTY_VALUE}</span>
          ),
      },
      {
        id: 'source',
        header: t('servers.source'),
        sortValue: (s) => s.source?.type ?? null,
        cell: (s) =>
          s.source ? (
            <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
              <SourceTypeLabel type={s.source.type} className="text-fg-muted" />
              <EnergyStatusBadge status={s.source.status} lastError={s.source.last_error} />
            </span>
          ) : (
            <Badge>{t('servers.noSource')}</Badge>
          ),
      },
      {
        id: 'watts',
        header: t('servers.live'),
        align: 'right',
        sortValue: (s) => s.watts,
        cell: (s) => <Power watts={s.watts} />,
      },
      {
        id: 'avg',
        header: t('servers.avg24h'),
        align: 'right',
        hideBelow: 'xl',
        sortValue: (s) => s.avg_watts_24h,
        cell: (s) => <Power watts={s.avg_watts_24h} className="text-fg-muted" />,
      },
      {
        id: 'mtd',
        header: t('servers.monthToDate'),
        align: 'right',
        hideBelow: 'sm',
        sortValue: (s) => s.month_to_date_kwh,
        cell: (s) => <Energy kwh={s.month_to_date_kwh} />,
      },
      {
        id: 'mtdCost',
        header: t('servers.monthToDateCost'),
        align: 'right',
        hideBelow: 'md',
        sortValue: (s) => firstAmount(s.month_to_date_cost),
        cell: (s) => <MoneyLines items={s.month_to_date_cost} className="items-end" />,
      },
      {
        id: 'forecast',
        header: t('servers.forecast'),
        align: 'right',
        hideBelow: 'lg',
        sortValue: (s) => firstAmount(s.forecast_cost),
        cell: (s) => (
          <MoneyLines
            items={s.forecast_cost}
            className="items-end text-fg-muted"
            format={(m) => formatMoney(m.amount, m.currency)}
          />
        ),
      },
      {
        id: 'coverage',
        header: t('servers.coverage'),
        align: 'right',
        hideBelow: 'xl',
        sortValue: (s) => s.coverage_pct,
        cell: (s) => (
          <span
            className={
              s.coverage_pct !== null && s.coverage_pct < 90 ? 'text-degraded' : 'text-fg-muted'
            }
          >
            {formatPercent(s.coverage_pct, { decimals: 0 })}
          </span>
        ),
      },
      {
        id: 'tariff',
        header: t('servers.tariff'),
        hideBelow: 'lg',
        sortValue: (s) => s.tariff?.price_per_kwh ?? null,
        cell: (s) =>
          s.tariff ? (
            <span className="flex flex-col text-xs">
              <span className="numeric text-fg">
                {t('units.perKwh', {
                  price: formatPrice(s.tariff.price_per_kwh, s.tariff.currency),
                })}
              </span>
              <span className="text-fg-subtle">
                {s.tariff.location ? s.tariff.location.name : t('tariffs.default.short')}
              </span>
            </span>
          ) : (
            <span className="text-xs text-fg-faint">{t('servers.noTariff')}</span>
          ),
      },
    ],
    [t],
  )
  return (
    <DataTable<EnergyServer>
      caption={t('servers.title')}
      columns={columns}
      rows={servers}
      getRowId={(s) => s.asset.id}
      loading={loading}
      error={error}
      onRetry={onRetry}
      clientSort
      skeletonRows={4}
      rowClassName={(s) => (s.source === null ? 'text-fg-muted' : undefined)}
    />
  )
}
