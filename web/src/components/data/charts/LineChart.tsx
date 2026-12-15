import { TimeSeriesChart, type TimeSeriesChartProps } from './TimeSeriesChart'

export type LineChartProps<T> = Omit<TimeSeriesChartProps<T>, 'variant' | 'stacked'>

/** Time series as lines (latency, load, comparisons). */
export function LineChart<T extends object>(props: LineChartProps<T>) {
  return <TimeSeriesChart {...props} variant="line" />
}
