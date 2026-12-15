import { describe, expect, it } from 'vitest'

import {
  auditActionId,
  buildAuditParams,
  fromLocalInput,
  isInvertedRange,
  toLocalInput,
} from './auditFilters'

const NOW = Date.parse('2026-12-15T12:00:00Z')
const page = { limit: 50, offset: 0 }

describe('buildAuditParams', () => {
  it('keeps valid filters and drops empty ones', () => {
    expect(
      buildAuditParams(
        { actor_type: 'user', action: ' user.* ', target_type: '', success: 'false' },
        page,
        NOW,
      ),
    ).toEqual({ limit: 50, offset: 0, actor_type: 'user', action: 'user.*', success: false })
  })

  it('ignores unknown actor types and success values', () => {
    expect(buildAuditParams({ actor_type: 'robot', success: 'maybe' }, page, NOW)).toEqual(page)
  })

  it('turns presets into a start date', () => {
    expect(buildAuditParams({ range: '24h' }, page, NOW).from).toBe('2026-12-14T12:00:00.000Z')
    expect(buildAuditParams({ range: '7d' }, page, NOW).from).toBe('2026-12-08T12:00:00.000Z')
  })

  it('uses from/to only for custom ranges', () => {
    const filters = { range: 'custom', from: '2026-12-01T00:00:00Z', to: 'nope' }
    expect(buildAuditParams(filters, page, NOW)).toEqual({
      ...page,
      from: '2026-12-01T00:00:00.000Z',
    })
    expect(buildAuditParams({ from: '2026-12-01T00:00:00Z' }, page, NOW).from).toBeUndefined()
  })

  it('caps free text at the server limit', () => {
    expect(buildAuditParams({ target_id: 'x'.repeat(300) }, page, NOW).target_id).toHaveLength(200)
  })
})

describe('isInvertedRange', () => {
  it('detects an end before the start', () => {
    expect(isInvertedRange('2026-12-02T00:00:00Z', '2026-12-01T00:00:00Z')).toBe(true)
    expect(isInvertedRange('2026-12-01T00:00:00Z', '2026-12-02T00:00:00Z')).toBe(false)
    expect(isInvertedRange(undefined, '2026-12-01T00:00:00Z')).toBe(false)
  })
})

describe('local datetime inputs', () => {
  it('round-trips through local time', () => {
    const iso = fromLocalInput('2026-12-15T09:30')
    expect(iso).not.toBeNull()
    expect(toLocalInput(iso ?? undefined)).toBe('2026-12-15T09:30')
  })
  it('handles empty and invalid values', () => {
    expect(fromLocalInput('')).toBeNull()
    expect(toLocalInput('garbage')).toBe('')
    expect(toLocalInput(undefined)).toBe('')
  })
})

describe('auditActionId', () => {
  it('makes action names safe for i18n keys', () => {
    expect(auditActionId('user.reset_password')).toBe('user_reset_password')
  })
})
