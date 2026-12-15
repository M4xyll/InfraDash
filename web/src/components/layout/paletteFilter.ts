/**
 * Command palette matching. cmdk's default fuzzy scorer matches letters in
 * order anywhere ("pve" finds "oPen tV modE"), which is noisy for an ops
 * console where people type host names and page names. Here every typed word
 * must appear as a substring of the item's searchable text; matches at the
 * start of a word rank higher.
 *
 * The palette runs cmdk with `shouldFilter={false}` and ranks its own
 * commands with `rankCommands`, so async server results and translated
 * labels never go stale inside cmdk's internal cache.
 */

const WORD_BOUNDARY = /[\s\-_./:@,]/

/** Lower-cases and strips accents so "reseau" finds "Réseau". */
export function normalizeForSearch(text: string): string {
  return text
    .normalize('NFD')
    .replace(/\p{Diacritic}/gu, '')
    .toLowerCase()
}

/**
 * Scores `text` against `search`: 0 hides the item, otherwise a score in
 * (0, 1] used for sorting (1 = every word matched at the start of the text).
 * Signature-compatible with cmdk's `filter` prop.
 */
export function paletteFilter(text: string, search: string, keywords?: readonly string[]): number {
  const tokens = normalizeForSearch(search).split(/\s+/).filter(Boolean)
  if (tokens.length === 0) return 1
  const haystack = normalizeForSearch(keywords && keywords.length > 0 ? keywords.join(' ') : text)
  let score = 0
  for (const token of tokens) {
    let index = haystack.indexOf(token)
    if (index === -1) return 0
    let best = 0.5
    while (index !== -1) {
      if (index === 0 || WORD_BOUNDARY.test(haystack.charAt(index - 1))) {
        best = index === 0 ? 1 : 0.8
        break
      }
      index = haystack.indexOf(token, index + 1)
    }
    score += best
  }
  return score / tokens.length
}

/**
 * Keeps the items matching `query`, best first; ties keep their original
 * order so navigation stays in sidebar order.
 */
export function rankCommands<T>(
  items: readonly T[],
  query: string,
  keywordsOf: (item: T) => readonly string[],
): T[] {
  if (!query.trim()) return [...items]
  return items
    .map((item, index) => ({ item, index, score: paletteFilter('', query, keywordsOf(item)) }))
    .filter((entry) => entry.score > 0)
    .sort((a, b) => b.score - a.score || a.index - b.index)
    .map((entry) => entry.item)
}
