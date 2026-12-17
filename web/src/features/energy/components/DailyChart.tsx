import { useTranslation } from 'react-i18next'
import { Bar, BarChart, CartesianGrid, Tooltip, XAxis, YAxis } from 'recharts'

import { chartAxis, chartGrid, seriesColor } from '@/components/data/charts/chartTheme'
import { formatDateFnsLocalized } from '@/components/data/charts/timeFormat'
import { Skeleton } from '@/components/ui/Skeleton'

import type { DailyPoint } from '../lib/dailyChart'
import { formatSmallMoney } from '../lib/money'
import { dayAsLocalDate } from '../lib/months'
import { formatEnergy } from '../lib/units'

const BAR_COLOR = seriesColor(0)
const HEIGHT = 220

/** Tooltip of a day: energy, then its cost in each currency that applied. */
function DayTooltip({ point }: { point: DailyPoint }) {
  const { t } = useTranslation('energy')
  return (
    <div className="min-w-40 rounded-md border border-line bg-surface-3 px-2.5 py-2 text-xs shadow-md">
      <div className="mb-1.5 text-fg-subtle">
        {formatDateFnsLocalized(dayAsLocalDate(point.day), 'EEEE d MMMM')}
      </div>
      <ul className="flex flex-col gap-1">
        <li className="flex items-center justify-between gap-4">
          <span className="flex items-center gap-1.5 text-fg-muted">
            <span
              aria-hidden
              className="h-0.5 w-2.5 rounded-full"
              style={{ backgroundColor: BAR_COLOR }}
            />
            {t('daily.energy')}
          </span>
          <span className="numeric font-medium text-fg">{formatEnergy(point.kwh)}</span>
        </li>
        {point.costs.map((c) => (
          <li key={c.currency} className="flex items-center justify-between gap-4">
            <span className="pl-4 text-fg-muted">{t('daily.cost', { currency: c.currency })}</span>
            <span className="numeric font-medium text-fg">
              {formatSmallMoney(c.amount, c.currency)}
            </span>
          </li>
        ))}
      </ul>
    </div>
  )
}

/**
 * kWh per UTC day of a month: one series, so no legend; costs stay in the
 * tooltip (a second y-axis in money would mix scales and currencies).
 */
export function DailyChart({
  points,
  loading,
  ariaLabel,
}: {
  points: readonly DailyPoint[] | undefined
  loading: boolean
  ariaLabel: string
}) {
  if (loading || !points)
    return <Skeleton className="w-full rounded-md" style={{ height: HEIGHT }} />
  return (
    <figure className="min-w-0" aria-label={ariaLabel}>
      <BarChart
        data={[...points]}
        responsive
        style={{ width: '100%', height: HEIGHT }}
        margin={{ top: 6, right: 4, bottom: 0, left: 0 }}
        accessibilityLayer
      >
        <CartesianGrid {...chartGrid} />
        <XAxis
          dataKey="dom"
          {...chartAxis}
          interval="preserveStartEnd"
          minTickGap={8}
          tickMargin={8}
        />
        <YAxis
          {...chartAxis}
          width={64}
          tickFormatter={(v: number) => formatEnergy(v)}
          allowDecimals
        />
        <Tooltip
          cursor={{ fill: 'var(--c-surface-2)' }}
          isAnimationActive={false}
          content={({ active, payload }) => {
            const point = payload?.[0]?.payload as DailyPoint | undefined
            if (!active || !point || point.kwh === null) return null
            return <DayTooltip point={point} />
          }}
        />
        <Bar
          dataKey="kwh"
          fill={BAR_COLOR}
          radius={[4, 4, 0, 0]}
          maxBarSize={22}
          isAnimationActive={false}
        />
      </BarChart>
    </figure>
  )
}
