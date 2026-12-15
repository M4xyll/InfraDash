import { describe, expect, it } from 'vitest'

import type { BackupTarget } from '@/api/types'

import {
  jobDefaults,
  jobSchema,
  targetDefaults,
  targetSchema,
  toJobRequest,
  toTargetRequest,
  toUpdateTargetRequest,
} from './backupSchemas'
import { buildReportCurl, buildWrapperScript, reportUrl, shellQuote } from './reportSnippet'
import { targetCapacity } from './targetCapacity'

const ASSET = '6a1f3c2e-9b8d-4e7f-a6b5-c4d3e2f1a0b9'
const TARGET = '1c2d3e4f-5a6b-4c7d-8e9f-0a1b2c3d4e5f'
const GiB = 1024 ** 3

const issues = (result: { error?: { issues: { path: PropertyKey[]; message: string }[] } }) =>
  Object.fromEntries((result.error?.issues ?? []).map((i) => [i.path.join('.'), i.message]))

describe('targetCapacity', () => {
  it('colours by the target threshold, critical at 95%', () => {
    expect(
      targetCapacity({ total_bytes: 100, used_bytes: 50, warn_threshold_pct: 85 }),
    ).toMatchObject({
      known: true,
      fillPct: 50,
      warnPct: 85,
      tone: 'accent',
      freeBytes: 50,
    })
    expect(targetCapacity({ total_bytes: 100, used_bytes: 70, warn_threshold_pct: 70 }).tone).toBe(
      'degraded',
    )
    expect(targetCapacity({ total_bytes: 100, used_bytes: 96, warn_threshold_pct: 85 }).tone).toBe(
      'down',
    )
    // A threshold above 95 still turns red only once reached.
    expect(targetCapacity({ total_bytes: 100, used_bytes: 97, warn_threshold_pct: 98 }).tone).toBe(
      'accent',
    )
  })

  it('handles unknown totals and stale overflows', () => {
    expect(
      targetCapacity({ total_bytes: 0, used_bytes: 10, warn_threshold_pct: 85 }),
    ).toMatchObject({
      known: false,
      tone: 'unknown',
    })
    const over = targetCapacity({ total_bytes: 100, used_bytes: 130, warn_threshold_pct: 85 })
    expect(over).toMatchObject({ fillPct: 100, usedPct: 130, freeBytes: 0, tone: 'down' })
  })
})

describe('targetSchema', () => {
  const base = { ...targetDefaults(), name: 'pbs-01' }

  it('requires asset and mountpoint for agent capacity', () => {
    expect(issues(targetSchema.safeParse({ ...base, capacity_source: 'agent' }))).toEqual({
      asset_id: 'backups:targetForm.errors.assetRequired',
      mountpoint: 'backups:targetForm.errors.mountpointRequired',
    })
    const parsed = targetSchema.parse({
      ...base,
      capacity_source: 'agent',
      asset_id: ASSET,
      mountpoint: '/mnt/backup',
      total_bytes: 5,
    })
    const body = toTargetRequest(parsed)
    expect(body).toMatchObject({
      capacity_source: 'agent',
      asset_id: ASSET,
      mountpoint: '/mnt/backup',
    })
    expect('total_bytes' in body).toBe(false)
  })

  it('sends location_id on update only when it changed (it may be inherited)', () => {
    const target = { id: TARGET, location: { id: ASSET, name: 'Paris' } } as unknown as BackupTarget
    const same = targetSchema.parse({ ...base, total_bytes: 10, location_id: ASSET })
    expect('location_id' in toUpdateTargetRequest(same, target)).toBe(false)
    const moved = targetSchema.parse({ ...base, total_bytes: 10, location_id: null })
    expect(toUpdateTargetRequest(moved, target)).toMatchObject({ location_id: null })
  })

  it('requires a total for manual capacity and clears the mountpoint', () => {
    expect(issues(targetSchema.safeParse(base))).toEqual({
      total_bytes: 'common:validation.required',
    })
    const parsed = targetSchema.parse({ ...base, total_bytes: 10 * GiB, mountpoint: '/stale' })
    expect(toTargetRequest(parsed)).toMatchObject({
      mountpoint: '',
      total_bytes: 10 * GiB,
      used_bytes: 0,
    })
    expect(issues(targetSchema.safeParse({ ...base, total_bytes: 1, used_bytes: 2 }))).toEqual({
      used_bytes: 'backups:targetForm.errors.usedAboveTotal',
    })
  })

  it('refuses credentials in the endpoint and bad thresholds', () => {
    const withCreds = { ...base, total_bytes: 1, endpoint: 'sftp://backup:hunter2@host.example' }
    expect(issues(targetSchema.safeParse(withCreds))).toEqual({
      endpoint: 'backups:targetForm.errors.credentials',
    })
    expect(
      targetSchema.safeParse({ ...base, total_bytes: 1, endpoint: 's3://bucket@eu-west' }).success,
    ).toBe(true)
    expect(
      issues(targetSchema.safeParse({ ...base, total_bytes: 1, warn_threshold_pct: 0 })),
    ).toEqual({
      warn_threshold_pct: 'common:validation.tooSmall',
    })
  })
})

describe('jobSchema', () => {
  it('requires a name and a target', () => {
    expect(Object.keys(issues(jobSchema.safeParse(jobDefaults())))).toEqual(['name', 'target_id'])
    const parsed = jobSchema.parse({
      ...jobDefaults(null, TARGET),
      name: 'Nightly',
      schedule: '0 2 * * *',
    })
    expect(toJobRequest(parsed)).toEqual({
      name: 'Nightly',
      target_id: TARGET,
      asset_id: null,
      schedule: '0 2 * * *',
      retention: '',
      enabled: true,
      notes: '',
    })
  })
})

describe('report snippets', () => {
  it('builds the endpoint URL', () => {
    expect(reportUrl('https://infra.example.com/', 'j1')).toBe(
      'https://infra.example.com/api/v1/backups/jobs/j1/report',
    )
  })

  it('quotes shell strings safely', () => {
    expect(shellQuote("it's")).toBe(`'it'\\''s'`)
  })

  it('builds a curl call with a token placeholder', () => {
    const curl = buildReportCurl('https://infra.example.com', 'j1', {
      status: 'success',
      sizeBytes: 1234.4,
      message: "Nightly's OK",
    })
    expect(curl).toContain('Authorization: Bearer $INFRADASH_TOKEN')
    expect(curl).toContain(
      `-d '{"status":"success","size_bytes":1234,"message":"Nightly'\\''s OK"}'`,
    )
    expect(curl.endsWith("'https://infra.example.com/api/v1/backups/jobs/j1/report'")).toBe(true)
    expect(buildReportCurl('http://x', 'j', { status: 'failed' })).toContain(
      `-d '{"status":"failed"}'`,
    )
  })

  it('wraps a command and reports its exit status', () => {
    const script = buildWrapperScript('https://infra.example.com', 'j1', '/usr/local/bin/backup.sh')
    expect(script).toContain(
      'if /usr/local/bin/backup.sh; then status=success; else status=failed; fi',
    )
    expect(script).toContain('\\"status\\":\\"$status\\"')
    expect(script).not.toMatch(/idt_/)
  })
})
