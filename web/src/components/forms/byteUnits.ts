/** IEC byte units used by ByteSizeInput. */
export const BYTE_UNITS = {
  KiB: 1024,
  MiB: 1024 ** 2,
  GiB: 1024 ** 3,
  TiB: 1024 ** 4,
  PiB: 1024 ** 5,
} as const

export type ByteUnit = keyof typeof BYTE_UNITS

/** Converts an amount in `unit` to whole bytes. */
export function toBytes(amount: number, unit: ByteUnit): number {
  return Math.round(amount * BYTE_UNITS[unit])
}

/** Largest unit in which `bytes` is ≥ 1 (falls back to the smallest offered unit). */
export function bestByteUnit(bytes: number | null, units: readonly ByteUnit[]): ByteUnit {
  const sorted = [...units].sort((a, b) => BYTE_UNITS[a] - BYTE_UNITS[b])
  const fallback = sorted.find((u) => u === 'GiB') ?? sorted[0] ?? 'GiB'
  if (bytes === null || !Number.isFinite(bytes) || bytes <= 0) return fallback
  let best: ByteUnit = sorted[0] ?? 'GiB'
  for (const u of sorted) if (bytes >= BYTE_UNITS[u]) best = u
  return best
}
