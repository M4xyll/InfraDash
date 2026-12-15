/**
 * Client-side password strength estimate for the strength meter. The server
 * enforces the actual policy (12–256 characters, not the username/email, not
 * a common password); this only helps people pick a good one.
 */

/** Server policy bounds (docs/api.md §1). */
export const PASSWORD_POLICY = { minLength: 12, maxLength: 256 } as const

export type PasswordScore = 0 | 1 | 2 | 3 | 4

export type PasswordIssue =
  'tooShort' | 'tooLong' | 'matchesIdentity' | 'common' | 'repetitive' | 'lowVariety'

export interface PasswordStrength {
  score: PasswordScore
  /** Estimated entropy in bits (after penalties). */
  bits: number
  /** Satisfies the length/identity rules the server checks. */
  meetsPolicy: boolean
  issues: PasswordIssue[]
}

const COMMON_FRAGMENTS = [
  'password',
  'passw0rd',
  'motdepasse',
  'infradash',
  'qwerty',
  'azerty',
  'admin',
  'letmein',
  'welcome',
  'changeme',
  'iloveyou',
  'dragon',
  'monkey',
  'secret',
  'root',
  'toor',
  'abc123',
  '123456',
  '654321',
]

const SEQUENCES = [
  'abcdefghijklmnopqrstuvwxyz',
  '01234567890',
  'qwertyuiop',
  'azertyuiop',
  'asdfghjkl',
  'qsdfghjklm',
]

function charsetSize(pw: string): { size: number; classes: number } {
  let lower = false
  let upper = false
  let digit = false
  let symbol = false
  let other = false
  for (const ch of pw) {
    if (/[a-z]/.test(ch)) lower = true
    else if (/[A-Z]/.test(ch)) upper = true
    else if (/[0-9]/.test(ch)) digit = true
    else if (/[\x20-\x7e]/.test(ch)) symbol = true
    else other = true
  }
  const size =
    (lower ? 26 : 0) + (upper ? 26 : 0) + (digit ? 10 : 0) + (symbol ? 33 : 0) + (other ? 100 : 0)
  const classes = [lower, upper, digit, symbol, other].filter(Boolean).length
  return { size, classes }
}

/**
 * Number of characters that add little information: runs of the same
 * character, keyboard/alphabet sequences and common words.
 */
function predictableChars(lowerPw: string): { count: number; common: boolean } {
  const chars = [...lowerPw]
  const weak = new Array<boolean>(chars.length).fill(false)
  // Repeats: every character equal to the previous one.
  for (let i = 1; i < chars.length; i++) if (chars[i] === chars[i - 1]) weak[i] = true
  // Sequences of 3+ (forwards or backwards).
  for (const seq of SEQUENCES) {
    const rev = [...seq].reverse().join('')
    for (let i = 0; i + 3 <= chars.length; i++) {
      const tri = chars.slice(i, i + 3).join('')
      if (seq.includes(tri) || rev.includes(tri)) {
        weak[i + 1] = true
        weak[i + 2] = true
      }
    }
  }
  // Common fragments count as a single character.
  let common = false
  for (const word of COMMON_FRAGMENTS) {
    let from = lowerPw.indexOf(word)
    while (from !== -1) {
      common = true
      for (let i = from + 1; i < from + word.length; i++) weak[i] = true
      from = lowerPw.indexOf(word, from + 1)
    }
  }
  return { count: weak.filter(Boolean).length, common }
}

/**
 * Estimates the strength of `password`. `identity` holds the username and
 * email address, which the password must not equal (or merely contain).
 */
export function estimatePasswordStrength(
  password: string,
  identity: readonly string[] = [],
): PasswordStrength {
  const issues: PasswordIssue[] = []
  const length = [...password].length
  if (length === 0) return { score: 0, bits: 0, meetsPolicy: false, issues: ['tooShort'] }

  const lower = password.toLowerCase()
  const ids = identity.map((s) => s.trim().toLowerCase()).filter(Boolean)
  const equalsIdentity = ids.includes(lower)
  const fragments = ids.flatMap((id) => [id, id.split('@')[0] ?? '']).filter((f) => f.length >= 3)
  const containsIdentity = fragments.some((f) => lower.includes(f))

  if (length < PASSWORD_POLICY.minLength) issues.push('tooShort')
  if (length > PASSWORD_POLICY.maxLength) issues.push('tooLong')
  if (equalsIdentity || containsIdentity) issues.push('matchesIdentity')

  const { size, classes } = charsetSize(password)
  const predictable = predictableChars(lower)
  if (predictable.common) issues.push('common')
  if (predictable.count >= length / 2) issues.push('repetitive')
  if (classes === 1 && length < 20) issues.push('lowVariety')

  const effective = Math.max(1, length - predictable.count)
  let bits = effective * Math.log2(Math.max(size, 2))
  if (containsIdentity) bits *= 0.5

  let score: PasswordScore = bits < 30 ? 0 : bits < 45 ? 1 : bits < 60 ? 2 : bits < 80 ? 3 : 4
  const meetsPolicy =
    length >= PASSWORD_POLICY.minLength && length <= PASSWORD_POLICY.maxLength && !equalsIdentity
  if (!meetsPolicy) score = Math.min(score, 1) as PasswordScore
  if (predictable.common || equalsIdentity) score = Math.min(score, 1) as PasswordScore
  return { score, bits: Math.round(bits), meetsPolicy, issues }
}
