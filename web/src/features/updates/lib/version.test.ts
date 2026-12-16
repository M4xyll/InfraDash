import { describe, expect, it } from 'vitest'

import { isNewerVersion, parseVersion } from './version'

describe('parseVersion', () => {
  it.each([
    ['3.0.1', { core: [3, 0, 1], pre: null }],
    ['v3.0.1', { core: [3, 0, 1], pre: null }],
    ['3.1.0-rc2', { core: [3, 1, 0], pre: 'rc2' }],
    ['3', { core: [3], pre: null }],
  ])('parses %s', (raw, expected) => {
    expect(parseVersion(raw)).toEqual(expected)
  })

  it.each(['', 'latest', '3.x', 'v', '3..1', '3.0.1+build'])(
    'rejects %s',
    (raw) => {
      expect(parseVersion(raw)).toBeNull()
    },
  )
})

describe('isNewerVersion', () => {
  it.each([
    ['3.0.1', 'v3.0.2', true],
    ['3.0.1', '3.1', true],
    ['3.0.1', 'v3.0.1', false],
    ['3.0.1', '3.0.0.9', false],
    ['3.0', '3.0.1', true],
    ['3.1.0', '3.1.0-rc1', false],
    ['3.1.0-rc1', '3.1.0', true],
    ['3.1.0-rc1', '3.1.0-rc2', true],
    ['3.0.1', 'not-a-version', false],
    ['who-knows', '3.1.0', false],
  ])('isNewerVersion(%s, %s) = %p', (current, candidate, expected) => {
    expect(isNewerVersion(current, candidate)).toBe(expected)
  })
})
