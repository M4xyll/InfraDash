/**
 * Paging of the TV problems board: when the list does not fit on screen it
 * rotates through pages instead of scrolling (nobody scrolls a wall screen).
 */

/** Number of pages (at least 1, even for an empty list). */
export function pageCount(total: number, perPage: number): number {
  if (!Number.isFinite(total) || total <= 0) return 1
  const size = Math.max(1, Math.floor(perPage))
  return Math.ceil(total / size)
}

/** Page shown at rotation step `tick` (wraps around; negative ticks are safe). */
export function pageAt(tick: number, count: number): number {
  const pages = Math.max(1, Math.floor(count))
  return ((Math.floor(tick) % pages) + pages) % pages
}

/** Items of one page. */
export function pageItems<T>(items: readonly T[], page: number, perPage: number): T[] {
  const size = Math.max(1, Math.floor(perPage))
  const start = pageAt(page, pageCount(items.length, size)) * size
  return items.slice(start, start + size)
}

/**
 * Rows of `rowHeight` separated by `gap` that fit in `available` pixels
 * (at least `min`, so a tiny screen still shows something).
 */
export function rowsThatFit(available: number, rowHeight: number, gap: number, min = 1): number {
  if (!(available > 0) || !(rowHeight > 0)) return min
  return Math.max(min, Math.floor((available + gap) / (rowHeight + Math.max(0, gap))))
}
