import { useId } from 'react'

import { cn } from '@/lib/cn'

export interface SparklineProps {
  /** Values in chronological order; null = gap. */
  data: readonly (number | null)[]
  /** Fixed y-domain; defaults to [min, max] of the data (0-based when all >= 0). */
  domain?: [number, number]
  /** CSS colour (token var), default current text colour. */
  color?: string
  /** Soft area under the line (default true). */
  area?: boolean
  /** Dot on the last value (default true). */
  endDot?: boolean
  height?: number
  className?: string
  /** Accessible summary, e.g. "CPU, last hour, 12 to 48%". Decorative when omitted. */
  label?: string
}

/** Tiny dependency-free trend line for tiles and table cells. */
export function Sparkline({
  data,
  domain,
  color = 'currentColor',
  area = true,
  endDot = true,
  height = 28,
  className,
  label,
}: SparklineProps) {
  const gradientId = useId()
  const values = data.filter((v): v is number => v !== null && Number.isFinite(v))
  const width = 100
  if (values.length < 2) {
    return <div aria-hidden className={cn('w-full', className)} style={{ height }} />
  }
  const min = domain?.[0] ?? Math.min(0, ...values)
  const max = domain?.[1] ?? Math.max(...values)
  const span = max - min || 1
  const stepX = width / (data.length - 1)
  const pad = 2
  const y = (v: number) => pad + (height - pad * 2) * (1 - (v - min) / span)

  const { line, fill, end } = buildPaths(data, stepX, height, y)

  return (
    <div
      role={label ? 'img' : undefined}
      aria-label={label}
      aria-hidden={label ? undefined : true}
      className={cn('relative w-full', className)}
      style={{ height, color }}
    >
      <svg
        viewBox={`0 0 ${width} ${height}`}
        preserveAspectRatio="none"
        className="absolute inset-0 size-full overflow-visible"
      >
        {area ? (
          <>
            <defs>
              <linearGradient id={gradientId} x1="0" x2="0" y1="0" y2="1">
                <stop offset="0%" stopColor="currentColor" stopOpacity="0.22" />
                <stop offset="100%" stopColor="currentColor" stopOpacity="0" />
              </linearGradient>
            </defs>
            <path d={fill} fill={`url(#${gradientId})`} stroke="none" />
          </>
        ) : null}
        <path
          d={line}
          fill="none"
          stroke="currentColor"
          strokeWidth="1.5"
          strokeLinejoin="round"
          strokeLinecap="round"
          vectorEffect="non-scaling-stroke"
        />
      </svg>
      {endDot && end ? (
        <span
          className="absolute size-[5px] -translate-x-1/2 -translate-y-1/2 rounded-full bg-current ring-2 ring-surface-1"
          style={{ left: `${end[0]}%`, top: end[1] }}
        />
      ) : null}
    </div>
  )
}

/** Builds the line and area paths, breaking segments at null values. */
function buildPaths(
  data: readonly (number | null)[],
  stepX: number,
  height: number,
  y: (v: number) => number,
): { line: string; fill: string; end: [number, number] | null } {
  let line = ''
  let fill = ''
  let segmentStartX: number | null = null
  let last: [number, number] | null = null
  const closeSegment = () => {
    if (segmentStartX !== null && last) fill += `L${last[0]},${height}L${segmentStartX},${height}Z`
    segmentStartX = null
  }
  for (let i = 0; i < data.length; i++) {
    const v = data[i]
    if (v === null || v === undefined || !Number.isFinite(v)) {
      closeSegment()
      continue
    }
    const px = i * stepX
    const py = y(v)
    if (segmentStartX === null) {
      line += `M${px},${py}`
      fill += `M${px},${height}L${px},${py}`
      segmentStartX = px
    } else {
      line += `L${px},${py}`
      fill += `L${px},${py}`
    }
    last = [px, py]
  }
  closeSegment()
  return { line, fill, end: last }
}
