import type { MonitorStatus, MonitorType } from '@/api/types'
import { MONITOR_STATUSES } from '@/lib/status'

import { MONITOR_TYPES } from './monitorSchema'

/** Narrows a URL value to a monitor status (null when absent or unknown). */
export function parseMonitorStatus(value: string | null | undefined): MonitorStatus | null {
  return (MONITOR_STATUSES as readonly string[]).includes(value ?? '')
    ? (value as MonitorStatus)
    : null
}

/** Narrows a URL value to a monitor type (null when absent or unknown). */
export function parseMonitorType(value: string | null | undefined): MonitorType | null {
  return (MONITOR_TYPES as readonly string[]).includes(value ?? '') ? (value as MonitorType) : null
}

const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

/** Keeps a URL value only if it looks like an id (never forwards junk to the API). */
export function parseId(value: string | null | undefined): string | null {
  return value && UUID_RE.test(value) ? value : null
}
