/**
 * Mountpoint choices for an agent-measured backup target, built from the
 * filesystems the agent reports on the chosen asset (`AssetDetail.filesystems`).
 */
import type { AssetFilesystem } from '@/api/types'

export interface MountpointChoice {
  mountpoint: string
  /** Null when the mountpoint is no longer reported (kept so an edit does not lose it). */
  fs: AssetFilesystem | null
}

/**
 * Filesystems sorted for picking a backup volume: largest first (backup
 * volumes are usually the big ones), then by path. A `current` mountpoint
 * missing from the report is kept at the top so editing never silently drops it.
 */
export function mountpointChoices(
  filesystems: readonly AssetFilesystem[],
  current?: string,
): MountpointChoice[] {
  const seen = new Set<string>()
  const choices: MountpointChoice[] = []
  for (const fs of [...filesystems].sort(
    (a, b) => b.total_bytes - a.total_bytes || a.mountpoint.localeCompare(b.mountpoint),
  )) {
    if (!fs.mountpoint || seen.has(fs.mountpoint)) continue
    seen.add(fs.mountpoint)
    choices.push({ mountpoint: fs.mountpoint, fs })
  }
  if (current && !seen.has(current)) choices.unshift({ mountpoint: current, fs: null })
  return choices
}
