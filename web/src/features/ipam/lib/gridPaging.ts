/**
 * Paging and keyboard maths of the IPv4 address grid. A page holds 256
 * slots (one /24); smaller subnets fit on a single page. Page numbers are
 * 0-based internally and shown 1-based.
 */
import { addressAt, parseAddress, type CidrInfo } from './cidr'

/** Slots per page: one /24. */
export const GRID_PAGE_SIZE = 256

/** Widest grid row (16 × 16 for a full /24). */
export const GRID_MAX_COLUMNS = 16

/** Number of pages for a subnet of `size` addresses (≥ 1). */
export function gridPageCount(size: bigint): number {
  if (size <= 0n) return 1
  const pages = (size + BigInt(GRID_PAGE_SIZE) - 1n) / BigInt(GRID_PAGE_SIZE)
  return Number(pages)
}

/** Clamps a (possibly user-typed) page index into range. */
export function clampPage(page: number, pageCount: number): number {
  if (!Number.isFinite(page)) return 0
  return Math.min(Math.max(0, Math.floor(page)), Math.max(0, pageCount - 1))
}

/** `offset` query parameter of a page. */
export function pageOffset(page: number): number {
  return page * GRID_PAGE_SIZE
}

/** Number of slots on `page` (the last page of a non /24-aligned range may be shorter). */
export function pageSlotCount(size: bigint, page: number): number {
  const start = BigInt(pageOffset(page))
  if (start >= size) return 0
  const remaining = size - start
  return Number(remaining < BigInt(GRID_PAGE_SIZE) ? remaining : BigInt(GRID_PAGE_SIZE))
}

/** First and last address of a page, plus its CIDR when the page is an aligned /24. */
export function pageRange(
  info: CidrInfo,
  page: number,
): { first: string; last: string; cidr: string | null } {
  const count = pageSlotCount(info.size, page)
  const start = pageOffset(page)
  const first = addressAt(info, start)
  const last = addressAt(info, start + Math.max(0, count - 1))
  const cidr = info.version === 4 && count === GRID_PAGE_SIZE ? `${first}/24` : null
  return { first, last, cidr }
}

/** Page holding `address`, or null when it is outside the subnet. */
export function pageForAddress(info: CidrInfo, address: string): number | null {
  const parsed = parseAddress(address)
  if (!parsed || parsed.version !== info.version) return null
  if (parsed.value < info.network || parsed.value > info.last) return null
  return Number((parsed.value - info.network) / BigInt(GRID_PAGE_SIZE))
}

/** Index of `address` inside its page, or null when it is outside the subnet. */
export function indexInPage(info: CidrInfo, address: string): number | null {
  const parsed = parseAddress(address)
  if (!parsed || parsed.version !== info.version) return null
  if (parsed.value < info.network || parsed.value > info.last) return null
  return Number((parsed.value - info.network) % BigInt(GRID_PAGE_SIZE))
}

/** Columns of the grid for a page of `count` cells. */
export function gridColumns(count: number): number {
  return Math.max(1, Math.min(GRID_MAX_COLUMNS, count))
}

export type GridKey =
  'ArrowLeft' | 'ArrowRight' | 'ArrowUp' | 'ArrowDown' | 'Home' | 'End' | 'PageUp' | 'PageDown'

/** Keys handled by the grid (WAI-ARIA grid pattern). */
export const GRID_KEYS: ReadonlySet<string> = new Set<GridKey>([
  'ArrowLeft',
  'ArrowRight',
  'ArrowUp',
  'ArrowDown',
  'Home',
  'End',
  'PageUp',
  'PageDown',
])

/**
 * Next active cell for a navigation key. Home/End move within the row
 * (to the first/last cell of the grid with `ctrl`); PageUp/PageDown jump to
 * the first/last row in the same column. Movement stops at the edges.
 */
export function moveIndex(
  index: number,
  key: GridKey,
  { count, columns, ctrl = false }: { count: number; columns: number; ctrl?: boolean },
): number {
  if (count <= 0) return 0
  const last = count - 1
  const current = Math.min(Math.max(0, index), last)
  const rowStart = current - (current % columns)
  const column = current % columns
  const lastRowStart = last - (last % columns)
  let next = current
  switch (key) {
    case 'ArrowLeft':
      next = current - 1
      break
    case 'ArrowRight':
      next = current + 1
      break
    case 'ArrowUp':
      next = current - columns
      break
    case 'ArrowDown':
      next = current + columns
      break
    case 'Home':
      next = ctrl ? 0 : rowStart
      break
    case 'End':
      next = ctrl ? last : Math.min(rowStart + columns - 1, last)
      break
    case 'PageUp':
      next = column
      break
    case 'PageDown':
      next = Math.min(lastRowStart + column, last)
      break
  }
  return next < 0 || next > last ? current : next
}
