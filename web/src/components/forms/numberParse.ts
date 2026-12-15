/** Parses user text into a number (accepts "," as decimal separator). */
export function parseNumberInput(text: string, decimal: boolean): number | null | 'invalid' {
  const trimmed = text.trim().replace(/\s/g, '')
  if (trimmed === '') return null
  const normalized = trimmed.replace(',', '.')
  const valid = decimal ? /^-?\d*\.?\d+$|^-?\d+\.$/.test(normalized) : /^-?\d+$/.test(normalized)
  if (!valid) return 'invalid'
  const n = Number(normalized)
  return Number.isFinite(n) ? n : 'invalid'
}
