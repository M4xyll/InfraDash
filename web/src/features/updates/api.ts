import { queryOptions, useQuery } from '@tanstack/react-query'

import { api } from '@/api/client'
import { shouldRetry } from '@/api/queryClient'

import { isNewerVersion, parseVersion } from './lib/version'

/** Repository whose releases feed the update check. */
export const GITHUB_REPO = 'M4xyll/InfraDash'

/** Human-facing releases page (fallback link when a release has no URL). */
export const GITHUB_RELEASES_URL = `https://github.com/${GITHUB_REPO}/releases`

const GITHUB_LATEST_API = `https://api.github.com/repos/${GITHUB_REPO}/releases/latest`

/** localStorage cache of the last successful GitHub check. */
const CACHE_KEY = 'infradash.updateCheck'
/** localStorage key holding the latest version the user dismissed. */
export const DISMISS_KEY = 'infradash.updateDismissed'

/** A cached release stays trusted for this long before a refetch. */
const CHECK_INTERVAL_MS = 6 * 60 * 60 * 1000

/** `GET /api/v1/version` (public): version the server is running. */
export interface ServerVersion {
  version: string
}

/** Latest stable GitHub release, as needed by the UI. */
export interface LatestRelease {
  /** Release tag, e.g. "v3.0.2". */
  version: string
  /** Release page URL. */
  url: string
  /** Release title. */
  name: string
}

export const serverVersionQueryOptions = queryOptions({
  queryKey: ['system', 'version'] as const,
  queryFn: ({ signal }) => api.get<ServerVersion>('/version', { signal }),
  staleTime: Number.POSITIVE_INFINITY,
  retry: shouldRetry,
})

/** The version the connected server runs (empty string while loading). */
export function useServerVersion() {
  return useQuery(serverVersionQueryOptions)
}

interface CachedRelease extends LatestRelease {
  checkedAt: number
}

function readCache(): CachedRelease | null {
  try {
    const raw = localStorage.getItem(CACHE_KEY)
    if (!raw) return null
    const parsed = JSON.parse(raw) as Partial<CachedRelease>
    if (
      typeof parsed.version !== 'string' ||
      typeof parsed.url !== 'string' ||
      typeof parsed.name !== 'string' ||
      typeof parsed.checkedAt !== 'number' ||
      !parseVersion(parsed.version)
    ) {
      return null
    }
    return parsed as CachedRelease
  } catch {
    return null
  }
}

function writeCache(release: LatestRelease, checkedAt: number): void {
  try {
    localStorage.setItem(CACHE_KEY, JSON.stringify({ ...release, checkedAt }))
  } catch {
    // Private mode / storage quota: the check simply runs more often.
  }
}

async function fetchLatestRelease(signal: AbortSignal): Promise<LatestRelease> {
  const response = await fetch(GITHUB_LATEST_API, {
    signal,
    headers: { Accept: 'application/vnd.github+json' },
  })
  if (!response.ok) {
    throw new Error(`github api: HTTP ${response.status}`)
  }
  const body = (await response.json()) as {
    tag_name?: unknown
    html_url?: unknown
    name?: unknown
  }
  const version = typeof body.tag_name === 'string' ? body.tag_name.trim() : ''
  if (!parseVersion(version)) {
    throw new Error('github api: unexpected response')
  }
  return {
    version,
    url:
      typeof body.html_url === 'string' && body.html_url !== ''
        ? body.html_url
        : GITHUB_RELEASES_URL,
    name: typeof body.name === 'string' && body.name !== '' ? body.name : version,
  }
}

const latestReleaseQueryOptions = queryOptions({
  queryKey: ['system', 'latest-release'] as const,
  queryFn: async ({ signal }) => {
    const release = await fetchLatestRelease(signal)
    writeCache(release, Date.now())
    return release
  },
  // The cache seeds the query: the badge renders instantly on reload and the
  // GitHub API is only hit when the cached check is older than the interval.
  initialData: () => {
    const cached = readCache()
    return cached ? { version: cached.version, url: cached.url, name: cached.name } : undefined
  },
  initialDataUpdatedAt: () => readCache()?.checkedAt,
  staleTime: CHECK_INTERVAL_MS,
  gcTime: Number.POSITIVE_INFINITY,
  retry: 0,
  refetchOnWindowFocus: false,
  refetchOnReconnect: false,
})

/** Everything the UI needs to show (or not show) the update badge. */
export function useUpdateCheck() {
  const server = useQuery(serverVersionQueryOptions)
  const release = useQuery(latestReleaseQueryOptions)
  const currentVersion = server.data?.version ?? ''
  const latest = release.data
  return {
    currentVersion,
    latestVersion: latest?.version ?? null,
    latestName: latest?.name ?? null,
    releaseUrl: latest?.url ?? GITHUB_RELEASES_URL,
    updateAvailable: Boolean(
      latest && currentVersion && isNewerVersion(currentVersion, latest.version),
    ),
    /** Date of the last successful GitHub check (ms epoch), or null. */
    checkedAt: release.dataUpdatedAt > 0 ? release.dataUpdatedAt : null,
    /** True while the very first lookups have not resolved. */
    pending: server.isPending || release.isPending,
    /** True when the GitHub check failed (offline, rate limit...). */
    failed: release.isError,
    /** True while a GitHub check is in flight. */
    checking: release.isFetching,
    refetch: release.refetch,
  }
}

// --- In-app updates (updater sidecar) -----------------------------------------

/** `GET /updates/status` [settings:write]. */
export interface UpdaterStatus {
  enabled: boolean
  version: string
  image: string
}

export const updaterStatusQueryOptions = queryOptions({
  queryKey: ['system', 'updater-status'] as const,
  queryFn: ({ signal }) => api.get<UpdaterStatus>('/updates/status', { signal }),
  staleTime: 60_000,
  retry: shouldRetry,
})

/** Whether this instance can install updates from the UI (settings:write only). */
export function useUpdaterStatus(options: { enabled?: boolean } = {}) {
  return useQuery({ ...updaterStatusQueryOptions, enabled: options.enabled ?? true })
}

/** Sidecar job states while an update runs. */
export interface UpdateJob {
  id: string
  image: string
  status: 'running' | 'done' | 'failed'
  log: string[]
  error?: string
  started_at: string
  finished_at?: string
}

/** `POST /updates/apply` [settings:write]: start installing `version`. */
export function applyUpdate(version: string, force = false): Promise<{ job_id: string }> {
  return api.post('/updates/apply', { version, force })
}

/** `GET /updates/jobs/{id}` [settings:write]. 503 while the server restarts. */
export function fetchUpdateJob(
  id: string,
  options: { signal?: AbortSignal } = {},
): Promise<UpdateJob> {
  return api.get<UpdateJob>(`/updates/jobs/${encodeURIComponent(id)}`, { signal: options.signal })
}

/**
 * Polls a sidecar update job every 2 s until it is done or failed. Polling
 * errors (the server restarts itself mid-update) keep the query in an error
 * state and resume once the server is back.
 */
export function useUpdateJob(id: string | null) {
  return useQuery({
    queryKey: ['system', 'update-job', id] as const,
    queryFn: ({ signal }) => fetchUpdateJob(id ?? '', { signal }),
    enabled: Boolean(id),
    refetchInterval: (query) => {
      const status = query.state.data?.status
      return status === 'done' || status === 'failed' ? false : 2_000
    },
    refetchIntervalInBackground: true,
    // The server is down for a few seconds during the restart: keep polling.
    retry: true,
    retryOnMount: true,
    gcTime: 0,
  })
}
