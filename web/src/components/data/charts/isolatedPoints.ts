/**
 * Series are drawn without dots and without bridging gaps (`connectNulls`
 * false), so a value whose neighbours are both missing would draw nothing:
 * a single sample after an outage, or the first reading of a new source.
 * Those points get a dot of their own.
 */
export function isIsolatedPoint(data: readonly object[], key: string, index: number): boolean {
  const valueAt = (i: number): unknown => (data[i] as Record<string, unknown> | undefined)?.[key]
  const present = (i: number) => {
    const v = valueAt(i)
    return typeof v === 'number' && Number.isFinite(v)
  }
  return present(index) && !present(index - 1) && !present(index + 1)
}
