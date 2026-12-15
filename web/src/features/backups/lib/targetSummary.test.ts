import { describe, expect, it } from 'vitest'

import type { AssetFilesystem, BackupTarget } from '@/api/types'

import { mountpointChoices } from './filesystems'
import { sortTargets, summarizeTargets } from './targetSummary'

const target = (over: Partial<BackupTarget>): BackupTarget => ({
  id: over.name ?? 't',
  name: 't',
  type: 'pbs',
  asset: null,
  location: null,
  provider: '',
  endpoint: '',
  capacity_source: 'manual',
  mountpoint: '',
  total_bytes: 0,
  used_bytes: 0,
  free_bytes: 0,
  usage_pct: 0,
  warn_threshold_pct: 85,
  jobs_count: 0,
  failed_jobs: 0,
  capacity_updated_at: null,
  notes: '',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
  ...over,
})

const fs = (mountpoint: string, total: number): AssetFilesystem => ({
  mountpoint,
  device: `/dev/${mountpoint.replace(/\W/g, '') || 'root'}`,
  fstype: 'ext4',
  total_bytes: total,
  used_bytes: 0,
  updated_at: '2026-01-01T00:00:00Z',
})

describe('summarizeTargets', () => {
  it('sums capacity of measured targets and every job counter', () => {
    const totals = summarizeTargets([
      target({ name: 'a', total_bytes: 1000, used_bytes: 900, jobs_count: 3, failed_jobs: 1 }),
      target({ name: 'b', total_bytes: 1000, used_bytes: 100, jobs_count: 2 }),
      // Unknown capacity (agent not reported yet): counts jobs, not bytes.
      target({ name: 'c', total_bytes: 0, used_bytes: 0, jobs_count: 4, failed_jobs: 2 }),
    ])
    expect(totals).toEqual({
      targets: 3,
      measured: 2,
      totalBytes: 2000,
      usedBytes: 1000,
      freeBytes: 1000,
      usagePct: 50,
      jobs: 9,
      failedJobs: 3,
      targetsAboveThreshold: 1,
    })
  })

  it('uses each target threshold and caps stale overflows', () => {
    const totals = summarizeTargets([
      target({ total_bytes: 100, used_bytes: 60, warn_threshold_pct: 60 }),
      target({ total_bytes: 100, used_bytes: 150 }),
    ])
    // 60 + 150 capped at its 100 total.
    expect(totals.usedBytes).toBe(160)
    expect(totals.freeBytes).toBe(40)
    expect(totals.targetsAboveThreshold).toBe(2)
  })

  it('handles an empty fleet', () => {
    expect(summarizeTargets([])).toMatchObject({ targets: 0, usagePct: null, freeBytes: 0 })
  })
})

describe('sortTargets', () => {
  it('sorts by name, case-insensitively and numerically', () => {
    const names = sortTargets([
      target({ name: 'pbs-10' }),
      target({ name: 'Box' }),
      target({ name: 'pbs-2' }),
      target({ name: 'archive' }),
    ]).map((t) => t.name)
    expect(names).toEqual(['archive', 'Box', 'pbs-2', 'pbs-10'])
  })
})

describe('mountpointChoices', () => {
  it('lists unique mountpoints, largest first', () => {
    const choices = mountpointChoices([
      fs('/', 50),
      fs('/mnt/backup', 4000),
      fs('/boot', 1),
      fs('/', 50),
    ])
    expect(choices.map((c) => c.mountpoint)).toEqual(['/mnt/backup', '/', '/boot'])
  })

  it('keeps a current mountpoint the agent no longer reports', () => {
    const choices = mountpointChoices([fs('/', 50)], '/srv/old')
    expect(choices[0]).toEqual({ mountpoint: '/srv/old', fs: null })
    expect(mountpointChoices([fs('/', 50)], '/')).toHaveLength(1)
  })
})
