import { CalendarDays } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { EnergyServer } from '@/api/types'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { Progress } from '@/components/ui/Progress'
import { Skeleton } from '@/components/ui/Skeleton'
import { formatPercent } from '@/lib/format'

import { formatPrice, formatSmallMoney } from '../../lib/money'
import { MoneyLines } from '../MoneyLines'
import { Energy, Power } from '../Quantity'

function Figure({ label, value, sub }: { label: ReactNode; value: ReactNode; sub?: ReactNode }) {
  return (
    <div className="flex min-w-0 flex-col gap-0.5">
      <dt className="text-xs text-fg-subtle">{label}</dt>
      <dd className="flex flex-col gap-0.5">
        <span className="text-lg font-display text-fg">{value}</span>
        {sub ? <span className="text-xs text-fg-muted">{sub}</span> : null}
      </dd>
    </div>
  )
}

/** This month for one server (its row of the summary): energy, costs, forecast, coverage, tariff. */
export function ServerMonthCard({
  row,
  loading,
  className,
}: {
  row: EnergyServer | null
  loading: boolean
  className?: string
}) {
  const { t } = useTranslation('energy')
  const money = (list: EnergyServer['month_to_date_cost']) => (
    <MoneyLines items={list} empty={t('serverMonth.noCost')} />
  )
  return (
    <Card className={className}>
      <CardHeader
        icon={<CalendarDays />}
        title={t('serverMonth.title')}
        description={t('serverMonth.description')}
      />
      <CardBody>
        {loading ? (
          <Skeleton className="h-32 w-full rounded-md" />
        ) : !row ? (
          <p className="text-sm text-fg-subtle">{t('serverMonth.none')}</p>
        ) : (
          <div className="flex flex-col gap-5">
            <dl className="grid grid-cols-2 gap-x-6 gap-y-4 lg:grid-cols-3">
              <Figure
                label={t('serverMonth.live')}
                value={<Power watts={row.watts} />}
                sub={
                  row.cost_per_hour
                    ? t('serverMonth.perHour', {
                        cost: formatSmallMoney(
                          row.cost_per_hour.amount,
                          row.cost_per_hour.currency,
                        ),
                      })
                    : undefined
                }
              />
              <Figure label={t('serverMonth.avg24h')} value={<Power watts={row.avg_watts_24h} />} />
              <Figure
                label={t('serverMonth.monthToDate')}
                value={<Energy kwh={row.month_to_date_kwh} />}
                sub={money(row.month_to_date_cost)}
              />
              <Figure
                label={t('serverMonth.forecast')}
                value={<Energy kwh={row.forecast_kwh} />}
                sub={money(row.forecast_cost)}
              />
              <Figure
                label={t('serverMonth.lastMonth')}
                value={<Energy kwh={row.last_month_kwh} />}
                sub={money(row.last_month_cost)}
              />
              <Figure
                label={t('serverMonth.tariff')}
                value={
                  row.tariff ? (
                    <span className="numeric">
                      {t('units.perKwh', {
                        price: formatPrice(row.tariff.price_per_kwh, row.tariff.currency),
                      })}
                    </span>
                  ) : (
                    <span className="text-fg-faint">{t('servers.noTariff')}</span>
                  )
                }
                sub={
                  row.tariff ? (
                    (row.tariff.location?.name ?? t('tariffs.default.short'))
                  ) : (
                    <Link
                      to="/energy/tariffs"
                      className="text-accent-ink underline-offset-2 hover:underline"
                    >
                      {t('serverMonth.setTariff')}
                    </Link>
                  )
                }
              />
            </dl>
            {row.coverage_pct !== null ? (
              <div className="flex flex-col gap-1.5">
                <div className="flex items-baseline justify-between gap-2 text-xs">
                  <span className="text-fg-subtle">{t('serverMonth.coverage')}</span>
                  <span className="numeric font-medium text-fg">
                    {formatPercent(row.coverage_pct, { decimals: 0 })}
                  </span>
                </div>
                <Progress
                  value={row.coverage_pct}
                  size="xs"
                  tone={row.coverage_pct < 90 ? 'degraded' : 'accent'}
                  aria-label={t('serverMonth.coverage')}
                />
                <p className="text-xs text-fg-subtle">{t('serverMonth.coverageHint')}</p>
              </div>
            ) : null}
          </div>
        )}
      </CardBody>
    </Card>
  )
}
