import type { AssetStatus } from '@/api/types'

/** Status of a node, with `none` for nodes that have no health (internet, location). */
export type NodeTone = AssetStatus | 'none'

/**
 * Static class names per status (Tailwind only sees literal strings) and the
 * CSS colour used by the minimap. Colours come from the status tokens, so
 * both themes stay AA.
 */
export const STATUS_STYLES: Record<
  NodeTone,
  { ring: string; border: string; text: string; solid: string; soft: string; fill: string }
> = {
  up: {
    ring: 'ring-up-solid/70',
    border: 'border-line',
    text: 'text-up',
    solid: 'bg-up-solid',
    soft: 'bg-up-soft',
    fill: 'var(--c-up-solid)',
  },
  down: {
    ring: 'ring-down-solid/80',
    border: 'border-down/50',
    text: 'text-down',
    solid: 'bg-down-solid',
    soft: 'bg-down-soft',
    fill: 'var(--c-down-solid)',
  },
  degraded: {
    ring: 'ring-degraded-solid/75',
    border: 'border-degraded/45',
    text: 'text-degraded',
    solid: 'bg-degraded-solid',
    soft: 'bg-degraded-soft',
    fill: 'var(--c-degraded-solid)',
  },
  unknown: {
    ring: 'ring-unknown-solid/60',
    border: 'border-line',
    text: 'text-unknown',
    solid: 'bg-unknown-solid',
    soft: 'bg-unknown-soft',
    fill: 'var(--c-unknown-solid)',
  },
  maintenance: {
    ring: 'ring-maintenance-solid/70',
    border: 'border-maintenance/40',
    text: 'text-maintenance',
    solid: 'bg-maintenance-solid',
    soft: 'bg-maintenance-soft',
    fill: 'var(--c-maintenance-solid)',
  },
  monitoring_off: {
    ring: 'ring-line-strong',
    border: 'border-line',
    text: 'text-fg-muted',
    solid: 'bg-fg-faint',
    soft: 'bg-surface-2',
    fill: 'var(--c-line-strong)',
  },
  none: {
    ring: 'ring-line-strong',
    border: 'border-line',
    text: 'text-fg-muted',
    solid: 'bg-fg-faint',
    soft: 'bg-surface-2',
    fill: 'var(--c-line-strong)',
  },
}

/** Tone of a possibly missing status. */
export function toneOf(status: AssetStatus | null | undefined): NodeTone {
  return status ?? 'none'
}
