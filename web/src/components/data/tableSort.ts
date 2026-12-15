/** Parses an API sort value ('name' / '-name'). */
export function parseSort(sort: string | undefined): { key: string; desc: boolean } | null {
  if (!sort) return null
  return sort.startsWith('-') ? { key: sort.slice(1), desc: true } : { key: sort, desc: false }
}

/** Next sort value when a column header is clicked: asc → desc → asc. */
export function nextSort(current: string | undefined, key: string): string {
  const parsed = parseSort(current)
  if (parsed?.key === key && !parsed.desc) return `-${key}`
  return key
}

type SortValue = string | number | boolean | null | undefined

/**
 * Comparator for client-side sorting: empty values always last (in both
 * directions), numbers numerically, strings with natural ordering ("web-2"
 * before "web-10").
 */
export function compareValues(a: SortValue, b: SortValue, desc = false): number {
  const aNull = a === null || a === undefined || a === ''
  const bNull = b === null || b === undefined || b === ''
  if (aNull || bNull) return aNull === bNull ? 0 : aNull ? 1 : -1
  let result: number
  if (typeof a === 'number' && typeof b === 'number') result = a - b
  else if (typeof a === 'boolean' && typeof b === 'boolean') result = Number(a) - Number(b)
  else
    result = String(a).localeCompare(String(b), undefined, { numeric: true, sensitivity: 'base' })
  return desc ? -result : result
}
