import { CalendarClock, CalendarDays, Coins, History, Zap } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import type { EnergySummary } from '@/api/types'
import { formatDateFnsLocalized } from '@/components/data/charts/timeFormat'
import { StatTile } from '@/components/data/StatTile'
import { Progress } from '@/components/ui/Progress'
import { EMPTY_VALUE, formatPercent } from '@/lib/format'

import { formatMoney, formatSmallMoney } from '../../lib/money'
import { monthAsLocalDate, shiftMonth } from '../../lib/months'
import { Energy, Power } from '../Quantity'

/**
 * Costs under a KPI, one line per currency ("€12.40 · $3.10" would
 * truncate). Energy without any cost means no tariff applied.
 */
function CostHint({ lines, kwh, noTariff }: { lines: string[]; kwh: number; noTariff: string }) {
  if (lines.length === 0) return kwh > 0 ? <span className="block">{noTariff}</span> : null
  return (
    <>
      {lines.map((line) => (
        <span key={line} className="block numeric">
          {line}
        </span>
      ))}
    </>
  )
}

/** Headline numbers: live power, cost per hour, this month, forecast, last month. */
export function EnergyKpis({
  summary,
  loading,
}: {
  summary: EnergySummary | undefined
  loading: boolean
}) {
  const { t } = useTranslation('energy')
  const live = summary?.live
  const costs = summary?.costs ?? []
  const energy = summary?.energy
  const month = summary?.month
  // Months are UTC: label them from the "YYYY-MM" string, not a local date.
  const utcMonth = month ? month.start.slice(0, 7) : null
  const monthLabel = utcMonth ? formatDateFnsLocalized(monthAsLocalDate(utcMonth), 'LLLL yyyy') : ''
  const lastMonthLabel = utcMonth
    ? formatDateFnsLocalized(monthAsLocalDate(shiftMonth(utcMonth, -1)), 'LLLL yyyy')
    : ''
  const noTariff = t('kpi.noTariff')
  const errors = live?.errors ?? 0

  const perHour = costs
    .filter((c) => c.cost_per_hour > 0)
    .map((c) => formatSmallMoney(c.cost_per_hour, c.currency))
  let perHourValue: ReactNode = perHour[0] ?? EMPTY_VALUE
  if (perHour.length > 1) {
    perHourValue = (
      <span className="flex flex-col gap-1 text-xl">
        {perHour.map((line) => (
          <span key={line}>{line}</span>
        ))}
      </span>
    )
  }
  const perHourHint =
    perHour.length > 0
      ? t('kpi.perHourHint')
      : (live?.watts ?? 0) > 0
        ? noTariff
        : t('kpi.noLiveDraw')

  return (
    <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-5">
      <StatTile
        label={t('kpi.live')}
        icon={<Zap />}
        loading={loading}
        tone={errors > 0 ? 'down' : 'neutral'}
        value={<Power watts={live?.watts} />}
        hint={
          live ? (
            <>
              <span className="block">
                {t('kpi.reporting', {
                  reporting: live.servers_reporting,
                  count: live.servers_configured,
                })}
              </span>
              {errors > 0 ? (
                <span className="block text-down">{t('kpi.errors', { count: errors })}</span>
              ) : null}
            </>
          ) : undefined
        }
      />
      <StatTile
        label={t('kpi.perHour')}
        icon={<Coins />}
        loading={loading}
        value={perHourValue}
        hint={summary ? perHourHint : undefined}
      />
      <StatTile
        label={t('kpi.monthToDate')}
        icon={<CalendarDays />}
        loading={loading}
        value={<Energy kwh={energy?.month_to_date_kwh} />}
        hint={
          energy ? (
            <CostHint
              kwh={energy.month_to_date_kwh}
              noTariff={noTariff}
              lines={costs
                .filter((c) => c.month_to_date > 0)
                .map((c) => formatMoney(c.month_to_date, c.currency))}
            />
          ) : undefined
        }
        sparkline={
          month ? (
            <div className="flex flex-col gap-1">
              <Progress
                value={month.elapsed_pct}
                size="xs"
                aria-label={t('kpi.elapsedAria', { month: monthLabel })}
              />
              <span className="text-2xs text-fg-subtle">
                {t('kpi.elapsed', {
                  pct: formatPercent(month.elapsed_pct, { decimals: 0 }),
                  month: monthLabel,
                })}
              </span>
            </div>
          ) : undefined
        }
      />
      <StatTile
        label={t('kpi.forecast')}
        icon={<CalendarClock />}
        loading={loading}
        value={<Energy kwh={energy?.forecast_kwh} />}
        hint={
          energy ? (
            <>
              <CostHint
                kwh={energy.forecast_kwh}
                noTariff={noTariff}
                lines={costs
                  .filter((c) => c.forecast > 0)
                  .map((c) => formatMoney(c.forecast, c.currency))}
              />
              <span className="block">{t('kpi.forecastHint', { month: monthLabel })}</span>
            </>
          ) : undefined
        }
      />
      <StatTile
        label={t('kpi.lastMonth')}
        icon={<History />}
        loading={loading}
        value={<Energy kwh={energy?.last_month_kwh} />}
        hint={
          energy ? (
            <>
              <CostHint
                kwh={energy.last_month_kwh}
                noTariff={noTariff}
                lines={costs
                  .filter((c) => c.last_month > 0)
                  .map((c) => formatMoney(c.last_month, c.currency))}
              />
              <span className="block">{lastMonthLabel}</span>
            </>
          ) : undefined
        }
      />
    </div>
  )
}
