import { useId, type ReactNode } from 'react'
import {
  Area,
  CartesianGrid,
  ComposedChart,
  Line,
  ReferenceLine,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'

import type { TimeRange } from '@/api/types'
import { Skeleton } from '@/components/ui/Skeleton'
import { cn } from '@/lib/cn'

import { ChartLegend } from './ChartLegend'
import { chartAxis, chartGrid, seriesColor, timeTick } from './chartTheme'
import { ChartTooltipCard } from './ChartTooltip'
import { isIsolatedPoint } from './isolatedPoints'
import { tooltipTitle } from './tooltipTitle'

export interface ChartSeries<T> {
  /** Field of each datum holding the value. */
  key: keyof T & string
  label: ReactNode
  /** Override the categorical colour (CSS colour or var()). */
  color?: string
}

export interface ChartReferenceLine {
  y: number
  label: string
}

export interface TimeSeriesChartProps<T> {
  data: readonly T[] | undefined
  series: readonly ChartSeries<T>[]
  /** Field holding the timestamp (default 'ts'). */
  xKey?: keyof T & string
  /** Value formatter for axis ticks and tooltip. */
  format: (value: number | null | undefined) => string
  /** Tick density / label format hint. */
  range?: TimeRange
  variant: 'area' | 'line'
  stacked?: boolean
  height?: number
  yDomain?: [number | 'auto' | 'dataMin' | 'dataMax', number | 'auto' | 'dataMin' | 'dataMax']
  referenceLines?: readonly ChartReferenceLine[]
  loading?: boolean
  /** Hide the legend (it is shown automatically for 2+ series). */
  hideLegend?: boolean
  /** Accessible description of the chart. */
  ariaLabel: string
  className?: string
}

/**
 * Shared implementation of AreaChart / LineChart: themed axes, hairline
 * grid, 2px lines, 10% area washes, crosshair tooltip, legend for 2+ series.
 */
export function TimeSeriesChart<T extends object>({
  data,
  series,
  xKey = 'ts' as keyof T & string,
  format,
  range,
  variant,
  stacked,
  height = 220,
  yDomain = [0, 'auto'],
  referenceLines,
  loading,
  hideLegend,
  ariaLabel,
  className,
}: TimeSeriesChartProps<T>) {
  const gradientPrefix = useId().replace(/:/g, '')
  const colors = series.map((s, i) => s.color ?? seriesColor(i))

  if (loading || !data) {
    return (
      <div className={cn('flex flex-col gap-3', className)}>
        <Skeleton className="w-full rounded-md" style={{ height }} />
      </div>
    )
  }

  // Recharts' generic data keys do not accept `keyof T & string` directly.
  const xDataKey: string = xKey
  const seriesKey = (s: ChartSeries<T>): string => s.key
  // A dot only where a value has no neighbour to draw a line to (see isolatedPoints).
  const isolatedDot =
    (s: ChartSeries<T>, color: string | undefined) =>
    ({ cx, cy, index }: { cx?: number; cy?: number; index?: number }) =>
      cx !== undefined &&
      cy !== undefined &&
      index !== undefined &&
      isIsolatedPoint(data, seriesKey(s), index) ? (
        <circle key={`${s.key}-${index}`} cx={cx} cy={cy} r={2.5} fill={color} />
      ) : (
        <g key={`${s.key}-${index ?? 'none'}`} />
      )

  return (
    <figure className={cn('flex min-w-0 flex-col gap-3', className)} aria-label={ariaLabel}>
      {series.length > 1 && !hideLegend ? (
        <ChartLegend
          items={series.map((s, i) => ({ key: s.key, label: s.label, color: colors[i] ?? '' }))}
        />
      ) : null}
      <ComposedChart
        data={data}
        responsive
        style={{ width: '100%', height }}
        margin={{ top: 6, right: 4, bottom: 0, left: 0 }}
        accessibilityLayer
      >
        <defs>
          {series.map((s, i) => (
            <linearGradient key={s.key} id={`${gradientPrefix}-${i}`} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor={colors[i]} stopOpacity={0.18} />
              <stop offset="100%" stopColor={colors[i]} stopOpacity={0.02} />
            </linearGradient>
          ))}
        </defs>
        <CartesianGrid {...chartGrid} />
        <XAxis
          dataKey={xDataKey}
          {...chartAxis}
          tickFormatter={timeTick(range)}
          minTickGap={48}
          tickMargin={8}
        />
        <YAxis
          {...chartAxis}
          width={64}
          domain={yDomain}
          tickFormatter={(v: number) => format(v)}
          tickMargin={4}
        />
        <Tooltip
          cursor={{ stroke: 'var(--c-line-strong)', strokeWidth: 1 }}
          isAnimationActive={false}
          content={({ active, label, payload }) => {
            if (!active || !payload || payload.length === 0) return null
            return (
              <ChartTooltipCard
                title={tooltipTitle(label)}
                format={format}
                entries={series.map((s, i) => {
                  const item = payload.find((p) => p.dataKey === s.key)
                  const raw = item?.value
                  return {
                    key: s.key,
                    label: s.label,
                    color: colors[i] ?? '',
                    value: typeof raw === 'number' ? raw : null,
                  }
                })}
              />
            )
          }}
        />
        {referenceLines?.map((r) => (
          <ReferenceLine
            key={r.label}
            y={r.y}
            stroke="var(--c-fg-subtle)"
            strokeWidth={1.5}
            strokeDasharray="6 4"
            ifOverflow="extendDomain"
            label={{
              value: r.label,
              position: 'insideTopRight',
              fill: 'var(--c-fg-subtle)',
              fontSize: 11,
            }}
          />
        ))}
        {series.map((s, i) =>
          variant === 'area' ? (
            <Area
              key={s.key}
              type="monotone"
              dataKey={seriesKey(s)}
              name={typeof s.label === 'string' ? s.label : s.key}
              stroke={colors[i]}
              strokeWidth={2}
              fill={`url(#${gradientPrefix}-${i})`}
              stackId={stacked ? 'stack' : undefined}
              connectNulls={false}
              isAnimationActive={false}
              dot={isolatedDot(s, colors[i])}
              activeDot={{ r: 4, strokeWidth: 2, stroke: 'var(--c-surface-1)' }}
            />
          ) : (
            <Line
              key={s.key}
              type="monotone"
              dataKey={seriesKey(s)}
              name={typeof s.label === 'string' ? s.label : s.key}
              stroke={colors[i]}
              strokeWidth={2}
              connectNulls={false}
              isAnimationActive={false}
              dot={isolatedDot(s, colors[i])}
              activeDot={{ r: 4, strokeWidth: 2, stroke: 'var(--c-surface-1)' }}
            />
          ),
        )}
      </ComposedChart>
    </figure>
  )
}
