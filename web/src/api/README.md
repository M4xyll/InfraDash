# src/api: data layer conventions

Everything that talks to the InfraDash server goes through this folder (the
foundation) or through `features/<feature>/api.ts` (feature teams). The JSON
contract is `docs/api.md`; the TypeScript mirror lives in `src/api/types/`.

## Files

| File             | Role                                                                                                                            |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------------- |
| `client.ts`      | `api.get/post/put/patch/delete` over `fetch`: `/api/v1` prefix, JSON, CSRF header, bearer kiosk token, `ApiError` on failure.   |
| `errors.ts`      | `ApiError` (`status`, `code`, `message`, `details`), `isApiError`, `hasStatus`, `hasCode`, `isConnectionError`, `isAbortError`. |
| `session.ts`     | In-memory CSRF token and auth mode (`session` cookie or `bearer` kiosk token); the "session lost" hook used by `SessionSync`.   |
| `params.ts`      | Query-string serialisation (`undefined`, `null` and `''` are skipped; arrays repeat the key).                                   |
| `queryClient.ts` | `createQueryClient()` defaults and `shouldRetry` (never retries 4xx).                                                           |
| `queryKeys.ts`   | Query-key roots and the foundation's own keys.                                                                                  |
| `hooks/`         | Hooks shared by several features: `useOverview`, `usePublicSettings`, `useSearch`.                                              |
| `types/`         | One file per API area, re-exported from `types/index.ts`.                                                                       |

## Calling the API

```ts
import { api } from '@/api/client'
import type { Asset, List } from '@/api/types'

// Always forward React Query's signal so navigation cancels the request.
queryFn: ({ signal }) => api.get<List<Asset>>('/assets', { params: list.params, signal })

// Unsafe methods get the X-CSRF-Token header automatically.
mutationFn: (body: CreateAssetRequest) => api.post<Asset>('/assets', body)

// Root endpoints (outside /api/v1):
api.get<HealthStatus>('/healthz', { base: '' })
```

Rules:

- Never call `fetch` directly from a component or a feature. The client adds
  the CSRF header, the bearer token in kiosk mode, the abort handling and the
  error mapping.
- Never store a token, password or secret in `localStorage`,
  `sessionStorage`, a query key or a log line. The only exception is the
  kiosk token, which `app/guards/kiosk.ts` keeps in `sessionStorage` for the
  lifetime of the TV tab.
- A 401 from any endpoint outside `/auth/*` and `/setup*` means the session
  ended: the client notifies `SessionSync`, which drops the cached `me` and the
  guard redirects to `/login?next=...`. Features never handle that case.

## Errors

Every failure is an `ApiError`:

| `status`  | `code`              | Meaning                                                                              |
| --------- | ------------------- | ------------------------------------------------------------------------------------ |
| `0`       | `network_error`     | Server unreachable (shown as "Can't reach the InfraDash server").                    |
| `4xx/5xx` | the server's `code` | Error envelope from `docs/api.md` (`validation_failed`, `conflict`, `forbidden`...). |
| any       | `invalid_response`  | A 2xx body that is not JSON.                                                         |

- Show errors with `describeError(error, t)` (`@/lib/errorMessage`) or
  `notify.error(error)` (`@/components/ui/toast`). Both translate the code.
- Mutations toast their error automatically. Opt out with
  `meta: { errorToast: false }` when the form shows the error inline.
- For a 422, call `applyApiErrorToForm(error, form)` from
  `@/components/forms`: it puts each `details[field]` message on the matching
  field and the rest in the form's root error.

## Query keys

Keys are arrays whose first element is a root from `queryRoots`
(`queryKeys.ts`). Roots are the usual unit of invalidation: the realtime
layer invalidates key prefixes when a topic emits (`TOPIC_INVALIDATIONS` in
`src/lib/realtime/invalidation.ts`):

| Realtime topic | Keys refreshed                                       |
| -------------- | ---------------------------------------------------- |
| `inventory`    | `assets`, `['topology', 'graph']` (not the layouts)  |
| `status`       | `assets`, `overview`, `status`, `monitors`, `agents` |
| `ddos`         | `ddos`, `overview`                                   |

Feature teams keep their keys in `features/<feature>/api.ts`, built as a
small factory so every key of the feature starts with the right root:

```ts
// features/inventory/api.ts
import { queryRoots } from '@/api/queryKeys'

export const assetKeys = {
  all: queryRoots.assets, // ['assets']
  list: (params: object) => [...queryRoots.assets, 'list', params] as const,
  detail: (id: string) => [...queryRoots.assets, 'detail', id] as const,
  metrics: (id: string, range: TimeRange) => [...queryRoots.metrics, 'asset', id, range] as const,
}
```

Conventions:

- Shape: `[root, kind, ...identity]`, where `kind` is `list`, `detail`,
  `usage` and so on. Put list parameters in a single object as the last
  element (`useListParams().params`), so a changed filter is a new key.
- After a successful mutation, invalidate the narrowest root that changed:
  `queryClient.invalidateQueries({ queryKey: assetKeys.all })`. Creating a
  VM also changes `topology` and `overview`; invalidate those roots too.
- If a new feature needs a new root, add it to `queryRoots` in the same
  change, and add it to `TOPIC_INVALIDATIONS` when a realtime topic covers it.
- `staleTime` defaults to 15 s. Live numbers (CPU, bandwidth) come from the
  realtime layer (`useLiveMetrics`, `useBandwidthTotal`), not from polling.

## Lists

Paginated endpoints return `List<T>` (`items`, `total`, `limit`, `offset`).
`useListParams` (`@/components/data`) keeps `q`, `sort`, `limit`, `offset`
and filters in the URL, and `DataTable` takes the `pagination` props:

```tsx
const list = useListParams({ defaultSort: 'name', filters: ['status', 'location_id'] })
const query = useQuery({
  queryKey: assetKeys.list(list.params),
  queryFn: ({ signal }) => api.get<List<Asset>>('/assets', { params: list.params, signal }),
  placeholderData: keepPreviousData,
})

<DataTable
  caption={t('servers.title')}
  rows={query.data?.items}
  loading={query.isPending}
  error={query.error}
  onRetry={() => void query.refetch()}
  sort={list.sort}
  onSortChange={list.setSort}
  pagination={{ total: query.data?.total ?? 0, limit: list.limit, offset: list.offset, onOffsetChange: list.setOffset }}
  ...
/>
```

## Types

`src/api/types/` mirrors `docs/api.md` field for field: snake_case
properties, `Timestamp` as an RFC 3339 string, byte counts as numbers, and
nullable fields typed `T | null` (never optional). A contract change goes to
`docs/api.md` first, then to the matching file in `types/`.
