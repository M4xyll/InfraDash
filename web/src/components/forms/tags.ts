/** API limits for tags (docs/api.md §3). */
export const TAG_LIMITS = { maxTags: 32, maxLength: 48 } as const

/** Lower-cases and strips characters outside [a-z0-9._:-]; null when empty. */
export function normalizeTag(raw: string): string | null {
  const tag = raw
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9._:-]/g, '')
    .slice(0, TAG_LIMITS.maxLength)
  return tag ? tag : null
}
