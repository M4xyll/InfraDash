/** Number of `true` leaves in react-hook-form's nested `dirtyFields`. */
export function countDirty(dirty: unknown): number {
  if (dirty === true) return 1
  if (Array.isArray(dirty)) return dirty.reduce<number>((n, v) => n + countDirty(v), 0)
  if (dirty && typeof dirty === 'object') {
    return Object.values(dirty).reduce<number>((n, v) => n + countDirty(v), 0)
  }
  return 0
}
