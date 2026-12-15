import { describe, expect, it } from 'vitest'

import { estimatePasswordStrength } from './passwordStrength'

describe('estimatePasswordStrength', () => {
  it('rates an empty password as 0 and failing policy', () => {
    const s = estimatePasswordStrength('')
    expect(s.score).toBe(0)
    expect(s.meetsPolicy).toBe(false)
    expect(s.issues).toContain('tooShort')
  })

  it('caps short passwords even when varied', () => {
    const s = estimatePasswordStrength('aB3$xY9!')
    expect(s.meetsPolicy).toBe(false)
    expect(s.score).toBeLessThanOrEqual(1)
  })

  it('flags common words and repetition', () => {
    expect(estimatePasswordStrength('Password1234!').issues).toContain('common')
    expect(estimatePasswordStrength('aaaaaaaaaaaaaaaa').issues).toContain('repetitive')
    expect(estimatePasswordStrength('abcdefghijklmnop').score).toBe(0)
  })

  it('rejects the username or email', () => {
    const s = estimatePasswordStrength('operator.jane', ['operator.jane', 'jane@example.com'])
    expect(s.meetsPolicy).toBe(false)
    expect(s.issues).toContain('matchesIdentity')
  })

  it('rates long random passphrases highly', () => {
    expect(estimatePasswordStrength('corral-Vintage-8-meadow-Pixel').score).toBe(4)
    expect(estimatePasswordStrength('tr7#Kq!m2Lp9xZ').score).toBeGreaterThanOrEqual(3)
  })

  it('keeps meaningful ordering', () => {
    const weak = estimatePasswordStrength('aaaaaaaaaaab')
    const strong = estimatePasswordStrength('Gx7!pQ2#vL9@')
    expect(strong.score).toBeGreaterThan(weak.score)
    expect(strong.meetsPolicy).toBe(true)
  })
})
