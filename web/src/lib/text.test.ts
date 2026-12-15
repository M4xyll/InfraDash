import { describe, expect, it } from 'vitest'

import { initials, splitAtSeparators } from './text'

describe('initials', () => {
  it('takes the first and last word', () => {
    expect(initials('Ada Lovelace')).toBe('AL')
    expect(initials('grace')).toBe('GR')
  })
})

describe('splitAtSeparators', () => {
  it('splits after dots, slashes and colons, keeping every character', () => {
    expect(splitAtSeparators('pve-par-01.infra.example.net')).toEqual([
      'pve-par-01.',
      'infra.',
      'example.',
      'net',
    ])
    expect(splitAtSeparators('/var/lib/vz')).toEqual(['/', 'var/', 'lib/', 'vz'])
    expect(splitAtSeparators('https://a.b/c').join('')).toBe('https://a.b/c')
  })

  it('leaves plain words whole', () => {
    expect(splitAtSeparators('v1-2-3')).toEqual(['v1-2-3'])
    expect(splitAtSeparators('')).toEqual([''])
  })
})
