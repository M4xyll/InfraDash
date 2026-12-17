import type {
  AssetStatus,
  BackupStatus,
  DDoSEventStatus,
  EnrollmentTokenState,
  IntegrationStatus,
  MonitorStatus,
  SlotStatus,
} from '@/api/types'

/**
 * Semantic tones. The five asset statuses map 1:1 to the status colours
 * (up=emerald, down=rose, degraded=amber, unknown=slate, maintenance=violet);
 * `accent` and `neutral` cover everything that is not a health state.
 */
export type StatusTone =
  'up' | 'down' | 'degraded' | 'unknown' | 'maintenance' | 'accent' | 'neutral'

export const ASSET_STATUSES: readonly AssetStatus[] = [
  'up',
  'down',
  'degraded',
  'unknown',
  'maintenance',
  'monitoring_off',
]
export const MONITOR_STATUSES: readonly MonitorStatus[] = ['up', 'down', 'unknown', 'paused']

/** Severity order used to sort problems (most severe first). */
export const ASSET_STATUS_SEVERITY: Record<AssetStatus, number> = {
  down: 0,
  degraded: 1,
  unknown: 2,
  maintenance: 3,
  monitoring_off: 3,
  up: 4,
}

/** Families of statuses rendered by StatusBadge / StatusDot. */
export type StatusKind =
  'asset' | 'monitor' | 'backup' | 'integration' | 'agent' | 'ddos' | 'token' | 'ip'

type ToneMap<T extends string> = Record<T, StatusTone>

const TONES: { [K in StatusKind]: ToneMap<string> } = {
  asset: {
    up: 'up',
    down: 'down',
    degraded: 'degraded',
    unknown: 'unknown',
    maintenance: 'maintenance',
    monitoring_off: 'neutral',
  } satisfies ToneMap<AssetStatus>,
  monitor: {
    up: 'up',
    down: 'down',
    unknown: 'unknown',
    paused: 'neutral',
  } satisfies ToneMap<MonitorStatus>,
  backup: {
    success: 'up',
    warning: 'degraded',
    failed: 'down',
    running: 'accent',
    unknown: 'unknown',
  } satisfies ToneMap<BackupStatus>,
  integration: {
    ok: 'up',
    error: 'down',
    pending: 'unknown',
    disabled: 'neutral',
  } satisfies ToneMap<IntegrationStatus>,
  agent: { online: 'up', offline: 'down', revoked: 'neutral' },
  ddos: { active: 'down', ended: 'neutral' } satisfies ToneMap<DDoSEventStatus>,
  token: {
    active: 'up',
    expired: 'neutral',
    exhausted: 'neutral',
    revoked: 'down',
  } satisfies ToneMap<EnrollmentTokenState>,
  ip: {
    assigned: 'accent',
    reserved: 'degraded',
    dhcp: 'maintenance',
    deprecated: 'unknown',
    free: 'neutral',
    network: 'neutral',
    broadcast: 'neutral',
    gateway: 'neutral',
    not_ours: 'neutral',
  } satisfies ToneMap<SlotStatus>,
}

/** Tone of a status value; unknown values fall back to `unknown`. */
export function statusTone(kind: StatusKind, status: string): StatusTone {
  return TONES[kind][status] ?? 'unknown'
}

/** i18n key of a status label (namespace "common"). */
export function statusLabelKey(kind: StatusKind, status: string): string {
  return `common:status.${kind}.${status}`
}

/** Tailwind classes per tone. Static strings so Tailwind can see them. */
export const TONE_CLASSES: Record<
  StatusTone,
  { text: string; solid: string; soft: string; border: string; ring: string }
> = {
  up: {
    text: 'text-up',
    solid: 'bg-up-solid',
    soft: 'bg-up-soft',
    border: 'border-up/30',
    ring: 'ring-up/40',
  },
  down: {
    text: 'text-down',
    solid: 'bg-down-solid',
    soft: 'bg-down-soft',
    border: 'border-down/30',
    ring: 'ring-down/40',
  },
  degraded: {
    text: 'text-degraded',
    solid: 'bg-degraded-solid',
    soft: 'bg-degraded-soft',
    border: 'border-degraded/30',
    ring: 'ring-degraded/40',
  },
  unknown: {
    text: 'text-unknown',
    solid: 'bg-unknown-solid',
    soft: 'bg-unknown-soft',
    border: 'border-unknown/30',
    ring: 'ring-unknown/40',
  },
  maintenance: {
    text: 'text-maintenance',
    solid: 'bg-maintenance-solid',
    soft: 'bg-maintenance-soft',
    border: 'border-maintenance/30',
    ring: 'ring-maintenance/40',
  },
  accent: {
    text: 'text-accent-ink',
    solid: 'bg-accent',
    soft: 'bg-accent-soft',
    border: 'border-accent-line',
    ring: 'ring-accent/40',
  },
  neutral: {
    text: 'text-fg-muted',
    solid: 'bg-fg-faint',
    soft: 'bg-surface-2',
    border: 'border-line',
    ring: 'ring-line-strong',
  },
}

/** Usage thresholds: returns the tone of a fill percentage. */
export function usageTone(pct: number | null | undefined, warnAt = 80, critAt = 95): StatusTone {
  if (pct === null || pct === undefined || !Number.isFinite(pct)) return 'unknown'
  if (pct >= critAt) return 'down'
  if (pct >= warnAt) return 'degraded'
  return 'accent'
}
