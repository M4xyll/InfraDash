import { useId, useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { Bar, CartesianGrid, ComposedChart, Line, Tooltip, XAxis, YAxis } from 'recharts'

import { chartAxis, chartGrid, seriesColor } from '@/components/data/charts/chartTheme'
import { ChartLegend } from '@/components/data/charts/ChartLegend'
import { ChartTooltipCard } from '@/components/data/charts/ChartTooltip'
import { formatDateFnsLocalized } from '@/components/data/charts/timeFormat'
import { Skeleton } from '@/components/ui/Skeleton'
import { formatBitrate, formatDate, formatNumber } from '@/lib/format'

import type { TimelineDay } from '../lib/timeline'

const ATTACKS_COLOR = seriesColor(0)
const PEAK_COLOR = seriesColor(1)
const Y_WIDTH = 56

/**
 * Attacks per day (bars) above the daily peak (line), as two synced charts:
 * each keeps a single y-axis in its own unit, the tooltip follows both.
 */
export function TimelineChart({
  days,
  loading,
}: {
  days: readonly TimelineDay[]
  loading: boolean
}) {
  const { t } = useTranslation('ddos')
  const syncId = useId()
  const data = useMemo(() => [...days], [days])
  if (loading) return <Skeleton className="h-[290px] w-full rounded-md" />

  const tooltip = (
    <Tooltip
      cursor={{ fill: 'var(--c-surface-2)', stroke: 'var(--c-line-strong)' }}
      isAnimationActive={false}
      content={({ active, payload }) => {
        const day = payload?.[0]?.payload as TimelineDay | undefined
        if (!active || !day) return null
        return (
          <ChartTooltipCard
            title={formatDate(`${day.day}T12:00:00`)}
            format={(v) => formatNumber(v)}
            entries={[
              {
                key: 'attacks',
                label: t('timeline.attacks'),
                color: ATTACKS_COLOR,
                value: day.attacks,
              },
            ]}
          />
        )
      }}
    />
  )
  const xAxis = (hide: boolean) => (
    <XAxis
      dataKey="day"
      {...chartAxis}
      hide={hide}
      tickFormatter={(d: string) => formatDateFnsLocalized(`${d}T12:00:00`, 'd MMM')}
      minTickGap={24}
      tickMargin={8}
    />
  )

  return (
    <figure className="flex min-w-0 flex-col gap-3" aria-label={t('timeline.aria')}>
      <ChartLegend
        items={[
          { key: 'attacks', label: t('timeline.attacks'), color: ATTACKS_COLOR },
          { key: 'peak', label: t('timeline.peak'), color: PEAK_COLOR },
        ]}
      />
      <ComposedChart
        data={data}
        syncId={syncId}
        responsive
        style={{ width: '100%', height: 160 }}
        margin={{ top: 6, right: 4, bottom: 0, left: 0 }}
        accessibilityLayer
      >
        <CartesianGrid {...chartGrid} />
        {xAxis(true)}
        <YAxis
          {...chartAxis}
          width={Y_WIDTH}
          allowDecimals={false}
          tickFormatter={(v: number) => formatNumber(v)}
        />
        {tooltip}
        <Bar
          dataKey="attacks"
          fill={ATTACKS_COLOR}
          radius={[3, 3, 0, 0]}
          maxBarSize={18}
          isAnimationActive={false}
        />
      </ComposedChart>
      <ComposedChart
        data={data}
        syncId={syncId}
        responsive
        style={{ width: '100%', height: 120 }}
        margin={{ top: 6, right: 4, bottom: 0, left: 0 }}
      >
        <CartesianGrid {...chartGrid} />
        {xAxis(false)}
        <YAxis {...chartAxis} width={Y_WIDTH} tickFormatter={(v: number) => formatBitrate(v)} />
        <Tooltip
          cursor={{ stroke: 'var(--c-line-strong)' }}
          isAnimationActive={false}
          content={({ active, payload }) => {
            const day = payload?.[0]?.payload as TimelineDay | undefined
            if (!active || !day) return null
            return (
              <ChartTooltipCard
                title={formatDate(`${day.day}T12:00:00`)}
                format={(v) => formatBitrate(v, { decimals: 1 })}
                entries={[
                  {
                    key: 'peak',
                    label: t('timeline.peak'),
                    color: PEAK_COLOR,
                    value: day.peak_bps,
                  },
                ]}
              />
            )
          }}
        />
        <Line
          type="monotone"
          dataKey="peak_bps"
          stroke={PEAK_COLOR}
          strokeWidth={2}
          connectNulls={false}
          dot={{ r: 2.5, fill: PEAK_COLOR, strokeWidth: 0 }}
          activeDot={{ r: 4, strokeWidth: 2, stroke: 'var(--c-surface-1)' }}
          isAnimationActive={false}
        />
      </ComposedChart>
    </figure>
  )
}
