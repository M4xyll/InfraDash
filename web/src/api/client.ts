import { ApiError, isAbortError, toErrorCode } from './errors'
import { withParams, type QueryParams } from './params'
import { authHeaders, notifyUnauthorized } from './session'

/** Base path of the REST API. */
export const API_BASE = '/api/v1'

export type HttpMethod = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'

export interface RequestOptions {
  /** Query parameters; undefined/null/'' values are skipped. */
  params?: QueryParams
  /** Abort signal (pass React Query's `signal`). */
  signal?: AbortSignal
  /** Extra headers. */
  headers?: Record<string, string>
  /**
   * Base prefix. Defaults to `/api/v1`; pass `''` for root endpoints such as
   * `/healthz`.
   */
  base?: string
}

const UNSAFE: ReadonlySet<HttpMethod> = new Set(['POST', 'PUT', 'PATCH', 'DELETE'])

/** Endpoints whose 401 is part of the normal flow (never triggers a "session expired"). */
function isAuthEndpoint(path: string): boolean {
  return path.startsWith('/auth/') || path.startsWith('/setup')
}

function isJson(response: Response): boolean {
  const type = response.headers.get('content-type') ?? ''
  return type.includes('application/json') || type.includes('+json')
}

async function readJson(response: Response): Promise<unknown> {
  const text = await response.text()
  if (!text) return undefined
  return JSON.parse(text) as unknown
}

async function toApiError(response: Response): Promise<ApiError> {
  if (isJson(response)) {
    try {
      const body = (await readJson(response)) as
        { error?: { code?: unknown; message?: unknown; details?: unknown } } | undefined
      const err = body?.error
      if (err && typeof err === 'object') {
        const details =
          err.details && typeof err.details === 'object'
            ? Object.fromEntries(
                Object.entries(err.details as Record<string, unknown>).map(([k, v]) => [
                  k,
                  String(v),
                ]),
              )
            : {}
        return new ApiError(
          response.status,
          toErrorCode(err.code),
          typeof err.message === 'string' ? err.message : response.statusText,
          details,
        )
      }
    } catch {
      // fall through to the generic mapping below
    }
  }
  if (response.status >= 500) {
    // No JSON envelope: a reverse proxy / dev proxy answered for a dead backend.
    return new ApiError(
      response.status,
      'unavailable',
      response.statusText || 'Service unavailable',
    )
  }
  return new ApiError(response.status, fallbackCode(response.status), response.statusText)
}

function fallbackCode(status: number): ApiError['code'] {
  switch (status) {
    case 400:
      return 'bad_request'
    case 401:
      return 'unauthorized'
    case 403:
      return 'forbidden'
    case 404:
      return 'not_found'
    case 409:
      return 'conflict'
    case 413:
      return 'payload_too_large'
    case 422:
      return 'validation_failed'
    case 429:
      return 'rate_limited'
    default:
      return 'internal'
  }
}

/**
 * Performs a JSON request against the InfraDash API.
 * Resolves with the parsed body (`undefined` for 204), rejects with ApiError
 * (or the original AbortError when `signal` fires).
 */
export async function request<T>(
  method: HttpMethod,
  path: string,
  body?: unknown,
  options: RequestOptions = {},
): Promise<T> {
  const base = options.base ?? API_BASE
  const url = withParams(`${base}${path}`, options.params)
  const headers: Record<string, string> = {
    Accept: 'application/json',
    ...authHeaders(UNSAFE.has(method)),
    ...options.headers,
  }
  const init: RequestInit = {
    method,
    headers,
    credentials: 'same-origin',
    signal: options.signal,
  }
  if (body !== undefined) {
    headers['Content-Type'] = 'application/json'
    init.body = JSON.stringify(body)
  }

  let response: Response
  try {
    response = await fetch(url, init)
  } catch (error) {
    if (isAbortError(error)) throw error
    throw new ApiError(0, 'network_error', 'Network request failed')
  }

  if (!response.ok) {
    const apiError = await toApiError(response)
    const sessionLost =
      (apiError.status === 401 || (apiError.status === 403 && apiError.code === 'mfa_required')) &&
      base === API_BASE &&
      !isAuthEndpoint(path)
    if (sessionLost) notifyUnauthorized()
    throw apiError
  }

  if (response.status === 204) return undefined as T
  try {
    return (await readJson(response)) as T
  } catch {
    throw new ApiError(
      response.status,
      'invalid_response',
      'The server returned an invalid response',
    )
  }
}

/** Typed REST helpers. Paths are relative to /api/v1 (e.g. `api.get('/assets')`). */
export const api = {
  get<T>(path: string, options?: RequestOptions): Promise<T> {
    return request<T>('GET', path, undefined, options)
  },
  post<T>(path: string, body?: unknown, options?: RequestOptions): Promise<T> {
    return request<T>('POST', path, body, options)
  },
  put<T>(path: string, body?: unknown, options?: RequestOptions): Promise<T> {
    return request<T>('PUT', path, body, options)
  },
  patch<T>(path: string, body?: unknown, options?: RequestOptions): Promise<T> {
    return request<T>('PATCH', path, body, options)
  },
  delete<T = void>(path: string, options?: RequestOptions): Promise<T> {
    return request<T>('DELETE', path, undefined, options)
  },
}
