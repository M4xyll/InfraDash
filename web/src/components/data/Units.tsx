import { cn } from '@/lib/cn'
import {
  bitrateParts,
  bytesParts,
  EMPTY_VALUE,
  formatNumber,
  formatPercent,
  type UnitParts,
} from '@/lib/format'

interface UnitValueProps {
  className?: string
  /** Fraction digits (default 1). */
  decimals?: number
}

function Parts({
  parts,
  className,
  title,
}: {
  parts: UnitParts | null
  className?: string
  title?: string
}) {
  if (!parts) return <span className={cn('text-fg-faint', className)}>{EMPTY_VALUE}</span>
  return (
    <span className={cn('numeric whitespace-nowrap', className)} title={title}>
      {parts.value}
      <span className="ml-[0.25em] text-[0.82em] font-normal text-fg-subtle">{parts.unit}</span>
    </span>
  )
}

/** Bytes with IEC units ("1.5 GiB"), unit de-emphasised. */
export function Bytes({
  value,
  className,
  decimals,
}: UnitValueProps & { value: number | null | undefined }) {
  return (
    <Parts
      parts={bytesParts(value, { decimals })}
      className={className}
      title={value === null || value === undefined ? undefined : `${formatNumber(value)} B`}
    />
  )
}

/** Bit rate with decimal units ("940 Mbps"). Pass `mbps` for capacities entered in Mbps. */
export function Bitrate({
  bps,
  mbps,
  className,
  decimals,
}: UnitValueProps & { bps?: number | null; mbps?: number | null }) {
  const value = bps ?? (mbps === null || mbps === undefined ? null : mbps * 1_000_000)
  return <Parts parts={bitrateParts(value, { decimals })} className={className} />
}

/** Percentage from a 0..100 value. */
export function Percent({
  value,
  className,
  decimals,
}: UnitValueProps & { value: number | null | undefined }) {
  const text = formatPercent(value, { decimals })
  return (
    <span
      className={cn(
        'numeric whitespace-nowrap',
        text === EMPTY_VALUE && 'text-fg-faint',
        className,
      )}
    >
      {text}
    </span>
  )
}

/** Plain number with locale grouping (and optional compact notation). */
export function Num({
  value,
  className,
  decimals = 0,
  compact,
}: UnitValueProps & { value: number | null | undefined; compact?: boolean }) {
  const text = formatNumber(value, { decimals, compact })
  return (
    <span
      className={cn(
        'numeric whitespace-nowrap',
        text === EMPTY_VALUE && 'text-fg-faint',
        className,
      )}
    >
      {text}
    </span>
  )
}
