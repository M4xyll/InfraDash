import type {
  CreateMonitorRequest,
  HttpMethod,
  Monitor,
  MonitorType,
  UpdateMonitorRequest,
} from '@/api/types'
import { zs } from '@/components/forms/schemas'
import { isIP } from '@/lib/ip'
import { z } from '@/lib/zod'

import {
  DEFAULT_EXPECTED_STATUS,
  normalizeExpectedStatus,
  parseExpectedStatus,
  type ExpectedStatusError,
} from './expectedStatus'

export const MONITOR_TYPES: readonly MonitorType[] = ['icmp', 'tcp', 'http']
export const HTTP_METHODS: readonly HttpMethod[] = ['GET', 'HEAD', 'POST']

/** Bounds of the server validation (validate_monitor.go and the table CHECK constraints). */
export const MONITOR_LIMITS = {
  name: 128,
  keyword: 256,
  interval: { min: 10, max: 86_400 },
  timeout: { min: 100, max: 60_000 },
  threshold: { min: 1, max: 20 },
  port: { min: 1, max: 65_535 },
} as const

/** Server defaults, also used to pre-fill the create form. */
export const MONITOR_DEFAULTS = {
  interval_seconds: 30,
  timeout_ms: 5_000,
  failure_threshold: 3,
} as const

/** Translation key of an expected-status parse error (namespace monitoring). */
export const EXPECTED_STATUS_ERROR_KEYS: Record<ExpectedStatusError, string> = {
  empty: 'monitoring:form.errors.expectedStatusEmpty',
  tooLong: 'monitoring:form.errors.expectedStatusTooLong',
  syntax: 'monitoring:form.errors.expectedStatusSyntax',
  outOfRange: 'monitoring:form.errors.expectedStatusRange',
  reversed: 'monitoring:form.errors.expectedStatusReversed',
}

// RFC 1123 host names: dot-separated labels of letters, digits and inner hyphens.
const HOSTNAME_RE =
  /^(?=.{1,253}$)[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)*\.?$/i
const HTTP_URL_RE = /^https?:\/\/[^\s/?#]+[^\s]*$/i

/** True for a host name or an IP address (ICMP and TCP targets). */
export function isHostTarget(value: string): boolean {
  return isIP(value) || HOSTNAME_RE.test(value)
}

/** True for an http(s) URL with a host (HTTP targets). */
export function isHttpTarget(value: string): boolean {
  return HTTP_URL_RE.test(value)
}

const bounded = (min: number, max: number) =>
  z
    .number({ error: 'common:validation.number' })
    .refine((n) => !Number.isNaN(n), 'common:validation.number')
    .refine((n) => Number.isInteger(n), 'common:validation.integer')
    .refine((n) => n >= min, 'common:validation.tooSmall')
    .refine((n) => n <= max, 'common:validation.tooLarge')
    .nullable()
    .refine((n) => n !== null, 'common:validation.required')

/** Create / edit form. Type-specific fields stay in the values but are ignored when irrelevant. */
export const monitorFormSchema = z
  .object({
    name: zs.requiredString(MONITOR_LIMITS.name),
    type: z.enum(['icmp', 'tcp', 'http']),
    target: z
      .string()
      .trim()
      .min(1, 'common:validation.required')
      .max(2048, 'common:validation.tooLong'),
    port: zs.nullableNumber({
      int: true,
      min: MONITOR_LIMITS.port.min,
      max: MONITOR_LIMITS.port.max,
    }),
    interval_seconds: bounded(MONITOR_LIMITS.interval.min, MONITOR_LIMITS.interval.max),
    timeout_ms: bounded(MONITOR_LIMITS.timeout.min, MONITOR_LIMITS.timeout.max),
    failure_threshold: bounded(MONITOR_LIMITS.threshold.min, MONITOR_LIMITS.threshold.max),
    http_method: z.enum(['GET', 'HEAD', 'POST']),
    expected_status: z.string(),
    http_keyword: z.string().max(MONITOR_LIMITS.keyword, 'common:validation.tooLong'),
    verify_tls: z.boolean(),
    enabled: z.boolean(),
    asset_id: z.string().nullable(),
  })
  .superRefine((v, ctx) => {
    const issue = (path: string, message: string) =>
      ctx.addIssue({ code: 'custom', path: [path], message })

    if (v.type === 'http') {
      if (v.target && !isHttpTarget(v.target)) issue('target', 'monitoring:form.errors.targetUrl')
      const parsed = parseExpectedStatus(v.expected_status)
      if (!parsed.ok) issue('expected_status', EXPECTED_STATUS_ERROR_KEYS[parsed.error])
    } else if (v.target && !isHostTarget(v.target)) {
      issue('target', 'monitoring:form.errors.targetHost')
    }
    if (v.type === 'tcp' && v.port === null) issue('port', 'monitoring:form.errors.portRequired')
    // The server accepts a timeout equal to the interval, not longer (runs would overlap).
    if (
      v.interval_seconds !== null &&
      v.timeout_ms !== null &&
      v.timeout_ms > v.interval_seconds * 1000
    ) {
      issue('timeout_ms', 'monitoring:form.errors.timeoutTooLong')
    }
  })

export type MonitorFormValues = z.input<typeof monitorFormSchema>
export type MonitorFormOutput = z.output<typeof monitorFormSchema>

/** Initial values: the monitor being edited, or server defaults (optionally bound to an asset). */
export function monitorFormDefaults(
  monitor?: Monitor | null,
  assetId?: string | null,
): MonitorFormValues {
  if (monitor) {
    return {
      name: monitor.name,
      type: monitor.type,
      target: monitor.target,
      port: monitor.port,
      interval_seconds: monitor.interval_seconds,
      timeout_ms: monitor.timeout_ms,
      failure_threshold: monitor.failure_threshold,
      http_method: monitor.http_method,
      expected_status: monitor.expected_status || DEFAULT_EXPECTED_STATUS,
      http_keyword: monitor.http_keyword,
      verify_tls: monitor.verify_tls,
      enabled: monitor.enabled,
      asset_id: monitor.asset?.id ?? null,
    }
  }
  return {
    name: '',
    type: 'http',
    target: '',
    port: null,
    ...MONITOR_DEFAULTS,
    http_method: 'GET',
    expected_status: DEFAULT_EXPECTED_STATUS,
    http_keyword: '',
    verify_tls: true,
    enabled: true,
    asset_id: assetId ?? null,
  }
}

/**
 * Request body: only the fields of the chosen type are sent (a TCP port on
 * an HTTP monitor would be rejected or, worse, silently kept).
 */
export function toMonitorRequest(values: MonitorFormOutput): CreateMonitorRequest {
  const body: CreateMonitorRequest = {
    asset_id: values.asset_id,
    name: values.name,
    type: values.type,
    target: values.target.trim(),
    port: values.type === 'tcp' ? values.port : null,
    interval_seconds: values.interval_seconds ?? MONITOR_DEFAULTS.interval_seconds,
    timeout_ms: values.timeout_ms ?? MONITOR_DEFAULTS.timeout_ms,
    failure_threshold: values.failure_threshold ?? MONITOR_DEFAULTS.failure_threshold,
    enabled: values.enabled,
  }
  if (values.type === 'http') {
    body.http_method = values.http_method
    body.expected_status = normalizeExpectedStatus(values.expected_status)
    // HEAD responses have no body to search.
    body.http_keyword = values.http_method === 'HEAD' ? '' : values.http_keyword.trim()
    body.verify_tls = values.verify_tls
  }
  return body
}

/** PATCH body for an edit: the full request (the type may have changed). */
export function toMonitorPatch(values: MonitorFormOutput): UpdateMonitorRequest {
  return toMonitorRequest(values)
}
