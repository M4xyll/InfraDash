import type { ReactNode } from 'react'

import { cn } from '@/lib/cn'
import { formatPercent } from '@/lib/format'
import { usageTone, type StatusTone } from '@/lib/status'

const toneStroke: Record<StatusTone, string> = {
  up: 'var(--c-up-solid)',
  down: 'var(--c-down-solid)',
  degraded: 'var(--c-degraded-solid)',
  unknown: 'var(--c-unknown-solid)',
  maintenance: 'var(--c-maintenance-solid)',
  accent: 'var(--c-accent)',
  neutral: 'var(--c-fg-faint)',
}

export interface GaugeProps {
  /** 0..100; null = no data. */
  value: number | null
  label?: ReactNode
  /** Center text (defaults to the formatted percentage). */
  display?: ReactNode
  /** Colour thresholds (percent). */
  warnAt?: number
  critAt?: number
  tone?: StatusTone
  size?: number
  className?: string
}

/** Radial 240° gauge for a single ratio (CPU, memory, capacity). */
export function Gauge({
  value,
  label,
  display,
  warnAt = 80,
  critAt = 95,
  tone,
  size = 112,
  className,
}: GaugeProps) {
  const r = 42
  const circumference = 2 * Math.PI * r
  const sweep = 240 / 360
  const track = circumference * sweep
  const pct = value === null ? 0 : Math.max(0, Math.min(100, value))
  const resolved = tone ?? usageTone(value, warnAt, critAt)
  return (
    <div
      className={cn('relative inline-grid place-items-center', className)}
      style={{ width: size, height: size }}
      role="meter"
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={value ?? undefined}
      aria-label={typeof label === 'string' ? label : undefined}
    >
      <svg viewBox="0 0 100 100" className="absolute inset-0 size-full rotate-[150deg]">
        <circle
          cx="50"
          cy="50"
          r={r}
          fill="none"
          stroke="var(--c-line)"
          strokeWidth="7"
          strokeLinecap="round"
          strokeDasharray={`${track} ${circumference}`}
        />
        <circle
          cx="50"
          cy="50"
          r={r}
          fill="none"
          stroke={toneStroke[resolved]}
          strokeWidth="7"
          strokeLinecap="round"
          strokeDasharray={`${(track * pct) / 100} ${circumference}`}
          className="transition-[stroke-dasharray] duration-700 ease-out"
        />
      </svg>
      <div className="relative flex flex-col items-center leading-tight">
        <span className="numeric text-lg font-semibold text-fg">
          {display ?? formatPercent(value, { decimals: 0 })}
        </span>
        {label ? <span className="text-2xs text-fg-subtle">{label}</span> : null}
      </div>
    </div>
  )
}
