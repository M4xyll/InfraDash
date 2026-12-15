/**
 * Random passwords for accounts created or reset by an administrator. The
 * alphabet drops look-alike characters (0/O, 1/l/I) because the password is
 * often read aloud or copied by hand once.
 */
export const PASSWORD_ALPHABET = 'abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789'

/** Groups of 5 characters joined by dashes: 4 groups ≈ 115 bits. */
export function generatePassword(
  groups = 4,
  fill: (buffer: Uint32Array<ArrayBuffer>) => void = (b) => {
    crypto.getRandomValues(b)
  },
): string {
  const n = PASSWORD_ALPHABET.length
  // Rejection sampling: values above the last full multiple of n would bias the draw.
  const limit = Math.floor(0x1_0000_0000 / n) * n
  const chars: string[] = []
  const buffer = new Uint32Array(1)
  while (chars.length < groups * 5) {
    fill(buffer)
    const value = buffer[0] ?? 0
    if (value < limit) chars.push(PASSWORD_ALPHABET[value % n] ?? 'a')
  }
  const parts: string[] = []
  for (let i = 0; i < groups; i++) parts.push(chars.slice(i * 5, i * 5 + 5).join(''))
  return parts.join('-')
}
