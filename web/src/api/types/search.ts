/** docs/api.md §9 "search". */
import type { Uuid } from './common'

export type SearchResultType = 'asset' | 'location' | 'subnet' | 'ip' | 'backup_target' | 'monitor'

export interface SearchResult {
  type: SearchResultType
  id: Uuid
  label: string
  sublabel: string
  status: string | null
  /** SPA path. */
  url: string
}

/** `GET /search` query (`q` ≥ 2 chars, `limit` ≤ 25). */
export interface SearchParams {
  q: string
  limit?: number
}
