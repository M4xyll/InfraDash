/** A query-string value accepted by the API client. */
export type ParamValue =
  string | number | boolean | Date | null | undefined | readonly (string | number | boolean)[]

export type QueryParams = Readonly<Record<string, ParamValue>> | object

/**
 * Serialises query parameters. `undefined`, `null`, `''` and empty arrays are
 * skipped so optional filters can be passed through unconditionally; arrays
 * are comma-joined (e.g. `include=containers,backups`); dates become RFC 3339.
 * Returns the string without the leading "?" ("" when nothing remains).
 */
export function serializeParams(params: QueryParams | undefined): string {
  if (!params) return ''
  const search = new URLSearchParams()
  for (const [key, raw] of Object.entries(params as Record<string, ParamValue>)) {
    if (raw === undefined || raw === null || raw === '') continue
    if (Array.isArray(raw)) {
      const parts = (raw as readonly (string | number | boolean)[]).filter(
        (v) => v !== '' && v !== null && v !== undefined,
      )
      if (parts.length > 0) search.append(key, parts.map(String).join(','))
      continue
    }
    if (raw instanceof Date) {
      search.append(key, raw.toISOString())
      continue
    }
    search.append(key, String(raw))
  }
  return search.toString()
}

/** Joins a path and serialised params. */
export function withParams(path: string, params: QueryParams | undefined): string {
  const qs = serializeParams(params)
  if (!qs) return path
  return path.includes('?') ? `${path}&${qs}` : `${path}?${qs}`
}
