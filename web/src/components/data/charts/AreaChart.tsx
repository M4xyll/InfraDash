import { TimeSeriesChart, type TimeSeriesChartProps } from './TimeSeriesChart'

export type AreaChartProps<T> = Omit<TimeSeriesChartProps<T>, 'variant'>

/** Time series as soft areas (CPU, memory, traffic). Supports `stacked`. */
export function AreaChart<T extends object>(props: AreaChartProps<T>) {
  return <TimeSeriesChart {...props} variant="area" />
}
