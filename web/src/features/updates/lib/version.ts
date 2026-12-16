/**
 * Semantic-version comparison for the update check, kept dependency-free and
 * tolerant of the shapes seen in the wild: "3.0.1", "v3.0.1", "3.1.0-rc2".
 */

const VERSION_RE = /^v?(\d+(?:\.\d+)*)(?:-([0-9A-Za-z.-]+))?$/

export interface ParsedVersion {
  /** Numeric core, e.g. [3, 0, 1]. */
  core: number[]
  /** Pre-release suffix ("rc2") or null for a stable release. */
  pre: string | null
}

/** Parses a version string; returns null when it is not a sane semver. */
export function parseVersion(raw: string): ParsedVersion | null {
  const match = VERSION_RE.exec(raw.trim())
  if (!match || !match[1]) return null
  return { core: match[1].split('.').map(Number), pre: match[2] ?? null }
}

/**
 * Reports whether `candidate` is strictly newer than `current`. Missing parts
 * count as zero (3.1 > 3.0.9), a pre-release is older than its release
 * (3.1.0-rc2 < 3.1.0) and unparseable values are never "newer".
 */
export function isNewerVersion(current: string, candidate: string): boolean {
  const from = parseVersion(current)
  const to = parseVersion(candidate)
  if (!from || !to) return false
  const len = Math.max(from.core.length, to.core.length)
  for (let i = 0; i < len; i++) {
    const diff = (to.core[i] ?? 0) - (from.core[i] ?? 0)
    if (diff !== 0) return diff > 0
  }
  if (to.pre === null) return from.pre !== null
  if (from.pre === null) return false
  return to.pre > from.pre
}
