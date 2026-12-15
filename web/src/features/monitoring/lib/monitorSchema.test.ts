import { describe, expect, it } from 'vitest'

import type { Monitor } from '@/api/types'

import {
  isHostTarget,
  isHttpTarget,
  monitorFormDefaults,
  monitorFormSchema,
  toMonitorRequest,
  type MonitorFormValues,
} from './monitorSchema'

const base = (patch: Partial<MonitorFormValues> = {}): MonitorFormValues => ({
  ...monitorFormDefaults(),
  name: 'Web',
  target: 'https://example.com/health',
  ...patch,
})

/** Paths of the issues reported for `values`. */
function issuePaths(values: MonitorFormValues): Record<string, string> {
  const result = monitorFormSchema.safeParse(values)
  if (result.success) return {}
  return Object.fromEntries(result.error.issues.map((i) => [i.path.join('.'), i.message]))
}

describe('targets', () => {
  it('accepts host names and IPs for ICMP/TCP', () => {
    expect(isHostTarget('db-1.internal')).toBe(true)
    expect(isHostTarget('10.0.0.1')).toBe(true)
    expect(isHostTarget('2001:db8::1')).toBe(true)
    expect(isHostTarget('https://example.com')).toBe(false)
    expect(isHostTarget('bad host')).toBe(false)
    expect(isHostTarget('-leading.example')).toBe(false)
  })

  it('accepts http(s) URLs for HTTP', () => {
    expect(isHttpTarget('https://example.com')).toBe(true)
    expect(isHttpTarget('http://10.0.0.1:8080/healthz?x=1')).toBe(true)
    expect(isHttpTarget('ftp://example.com')).toBe(false)
    expect(isHttpTarget('example.com')).toBe(false)
    expect(isHttpTarget('https://')).toBe(false)
  })
})

describe('monitorFormSchema', () => {
  it('accepts the defaults with a name and an URL', () => {
    expect(monitorFormSchema.safeParse(base()).success).toBe(true)
  })

  it('requires a port for TCP and a host target', () => {
    const paths = issuePaths(base({ type: 'tcp', target: 'https://example.com' }))
    expect(paths.port).toBe('monitoring:form.errors.portRequired')
    expect(paths.target).toBe('monitoring:form.errors.targetHost')
  })

  it('validates HTTP URLs and the expected status syntax', () => {
    const paths = issuePaths(base({ target: 'example.com', expected_status: '2xx' }))
    expect(paths.target).toBe('monitoring:form.errors.targetUrl')
    expect(paths.expected_status).toBe('monitoring:form.errors.expectedStatusSyntax')
  })

  it('ignores the expected status of non-HTTP monitors', () => {
    const values = base({ type: 'icmp', target: '10.0.0.1', expected_status: '' })
    expect(monitorFormSchema.safeParse(values).success).toBe(true)
  })

  it('enforces server bounds and a timeout no longer than the interval', () => {
    expect(issuePaths(base({ interval_seconds: 5 })).interval_seconds).toBe(
      'common:validation.tooSmall',
    )
    expect(issuePaths(base({ failure_threshold: null })).failure_threshold).toBe(
      'common:validation.required',
    )
    expect(issuePaths(base({ interval_seconds: 10, timeout_ms: 10_001 })).timeout_ms).toBe(
      'monitoring:form.errors.timeoutTooLong',
    )
    // Equal is accepted, like the server does.
    expect(
      issuePaths(base({ interval_seconds: 10, timeout_ms: 10_000 })).timeout_ms,
    ).toBeUndefined()
    expect(issuePaths(base({ name: 'n'.repeat(129) })).name).toBe('common:validation.tooLong')
    expect(issuePaths(base({ http_keyword: 'k'.repeat(257) })).http_keyword).toBe(
      'common:validation.tooLong',
    )
  })
})

describe('toMonitorRequest', () => {
  it('drops fields that do not apply to the type', () => {
    const tcp = monitorFormSchema.parse(base({ type: 'tcp', target: 'db.lan', port: 5432 }))
    const body = toMonitorRequest(tcp)
    expect(body).toMatchObject({ type: 'tcp', target: 'db.lan', port: 5432 })
    expect(body).not.toHaveProperty('expected_status')
    expect(body).not.toHaveProperty('http_method')
  })

  it('normalizes HTTP fields and clears the keyword of HEAD checks', () => {
    const http = monitorFormSchema.parse(
      base({ http_method: 'HEAD', http_keyword: 'ok', expected_status: ' 200 , 301 - 302 ' }),
    )
    expect(toMonitorRequest(http)).toMatchObject({
      port: null,
      http_method: 'HEAD',
      http_keyword: '',
      expected_status: '200,301-302',
      verify_tls: true,
    })
  })
})

describe('monitorFormDefaults', () => {
  it('pre-fills an edit from the monitor and a create from an asset', () => {
    const monitor = {
      name: 'DB',
      type: 'tcp',
      target: 'db.lan',
      port: 5432,
      interval_seconds: 60,
      timeout_ms: 2000,
      failure_threshold: 2,
      http_method: 'GET',
      expected_status: '',
      http_keyword: '',
      verify_tls: true,
      enabled: false,
      asset: { id: 'a1', kind: 'server', name: 'db', status: 'up' },
    } as Monitor
    expect(monitorFormDefaults(monitor)).toMatchObject({
      type: 'tcp',
      port: 5432,
      expected_status: '200-399',
      enabled: false,
      asset_id: 'a1',
    })
    expect(monitorFormDefaults(null, 'a2').asset_id).toBe('a2')
  })
})
