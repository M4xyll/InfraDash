/** Up to two initials from a display name ("Ada Lovelace" → "AL"). */
export function initials(name: string): string {
  const parts = name
    .trim()
    .split(/[\s._-]+/)
    .filter(Boolean)
  const first = parts[0]?.[0] ?? '?'
  const second = parts.length > 1 ? (parts[parts.length - 1]?.[0] ?? '') : (parts[0]?.[1] ?? '')
  return (first + second).toUpperCase()
}

/**
 * Splits identifier-like text (hostnames, paths, URLs) after its separators.
 * Callers put a <wbr> between the parts: browsers only break such text at
 * hyphens, which cuts a label in two ("pve-par-" / "01.infra.example.net").
 */
export function splitAtSeparators(text: string): string[] {
  return text.split(/(?<=[./:@_=,?&])/)
}
