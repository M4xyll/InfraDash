import { useCallback, useMemo } from 'react'
import { useSearchParams } from 'react-router'

export interface ListParamsOptions<K extends string> {
  /** Default `sort` (e.g. 'name'). */
  defaultSort?: string
  /** Default page size (default 50). */
  defaultLimit?: number
  /** Extra URL-backed filters (e.g. ['status', 'location_id']). */
  filters?: readonly K[]
}

export interface ListParamsState<K extends string> {
  q: string
  sort: string | undefined
  limit: number
  offset: number
  filters: Record<K, string | undefined>
  /** Ready to pass to `api.get(path, { params })`. */
  params: { q: string; sort: string | undefined; limit: number; offset: number } & Record<
    K,
    string | undefined
  >
  /** True when q or any filter is set. */
  isFiltered: boolean
  setQ: (q: string) => void
  setSort: (sort: string) => void
  setOffset: (offset: number) => void
  setLimit: (limit: number) => void
  setFilter: (key: K, value: string | null | undefined) => void
  clearFilters: () => void
}

/**
 * List state (search, sort, pagination, filters) stored in the URL so views
 * are shareable and survive reloads. Changing q/filters resets the offset.
 *
 *   const list = useListParams({ defaultSort: 'name', filters: ['status'] })
 *   useQuery({ queryKey: ['assets', 'list', list.params], queryFn: ... })
 */
export function useListParams<K extends string = never>(
  options: ListParamsOptions<K> = {},
): ListParamsState<K> {
  const { defaultSort, defaultLimit = 50, filters: filterKeys = [] } = options
  const [searchParams, setSearchParams] = useSearchParams()
  const filterKeyList = filterKeys.join(',')

  const update = useCallback(
    (mutate: (p: URLSearchParams) => void, replace = false) => {
      setSearchParams(
        (prev) => {
          const next = new URLSearchParams(prev)
          mutate(next)
          return next
        },
        { replace },
      )
    },
    [setSearchParams],
  )

  return useMemo(() => {
    const keys = filterKeyList ? (filterKeyList.split(',') as K[]) : []
    const q = searchParams.get('q') ?? ''
    const sort = searchParams.get('sort') ?? defaultSort
    const rawLimit = Number(searchParams.get('limit'))
    const limit =
      Number.isFinite(rawLimit) && rawLimit > 0 ? Math.min(500, Math.floor(rawLimit)) : defaultLimit
    const rawOffset = Number(searchParams.get('offset'))
    const offset = Number.isFinite(rawOffset) && rawOffset > 0 ? Math.floor(rawOffset) : 0
    const filters = Object.fromEntries(
      keys.map((k) => [k, searchParams.get(k) ?? undefined]),
    ) as Record<K, string | undefined>

    const setOrDelete = (p: URLSearchParams, key: string, value: string | null | undefined) => {
      if (value === null || value === undefined || value === '') p.delete(key)
      else p.set(key, value)
    }

    return {
      q,
      sort,
      limit,
      offset,
      filters,
      params: { q, sort, limit, offset, ...filters },
      isFiltered: q !== '' || keys.some((k) => filters[k] !== undefined),
      setQ: (value) =>
        update((p) => {
          setOrDelete(p, 'q', value)
          p.delete('offset')
        }, true),
      setSort: (value) =>
        update((p) => {
          setOrDelete(p, 'sort', value === defaultSort ? null : value)
          p.delete('offset')
        }),
      setOffset: (value) =>
        update((p) => setOrDelete(p, 'offset', value > 0 ? String(value) : null)),
      setLimit: (value) =>
        update((p) => {
          setOrDelete(p, 'limit', value === defaultLimit ? null : String(value))
          p.delete('offset')
        }),
      setFilter: (key, value) =>
        update((p) => {
          setOrDelete(p, key, value)
          p.delete('offset')
        }),
      clearFilters: () =>
        update((p) => {
          p.delete('q')
          keys.forEach((k) => p.delete(k))
          p.delete('offset')
        }),
    }
  }, [searchParams, defaultSort, defaultLimit, filterKeyList, update])
}
