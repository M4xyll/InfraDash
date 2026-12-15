import { describe, expect, it } from 'vitest'

import { PASSWORD_POLICY } from '@/features/auth/lib/passwordStrength'

import { generatePassword, PASSWORD_ALPHABET } from './passwordGenerator'

describe('generatePassword', () => {
  it('meets the server policy', () => {
    const pw = generatePassword()
    expect(pw).toMatch(/^[a-zA-Z0-9]{5}(-[a-zA-Z0-9]{5}){3}$/)
    expect(pw.length).toBeGreaterThanOrEqual(PASSWORD_POLICY.minLength)
  })

  it('only uses the unambiguous alphabet', () => {
    const pw = generatePassword(8).replaceAll('-', '')
    for (const c of pw) expect(PASSWORD_ALPHABET).toContain(c)
    expect(pw).not.toMatch(/[0O1lI]/)
  })

  it('rejects biased draws', () => {
    const values = [0xffff_ffff, 0, 1, 2, 3, 4]
    let i = 0
    const random = (b: Uint32Array) => {
      b[0] = values[i++ % values.length] ?? 0
    }
    expect(generatePassword(1, random)).toBe('abcde')
  })

  it('differs between calls', () => {
    expect(generatePassword()).not.toBe(generatePassword())
  })
})
