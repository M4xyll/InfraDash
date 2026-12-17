import type { ErrorCode } from './types'

/** Client-side codes for failures that never reached the API handler. */
export type ClientErrorCode =
  /** fetch() failed: server down, DNS, offline, CORS. */
  | 'network_error'
  /** A proxy or the server answered 5xx without a JSON error body. */
  | 'unavailable'
  /** 2xx with a body that is not valid JSON. */
  | 'invalid_response'

export type ApiErrorCode = ErrorCode | ClientErrorCode

/**
 * Error thrown by the API client for every non-2xx response and transport
 * failure. `details` maps field names to messages on 422 responses.
 */
export class ApiError extends Error {
  readonly status: number
  readonly code: ApiErrorCode
  readonly details: Readonly<Record<string, string>>

  constructor(
    status: number,
    code: ApiErrorCode,
    message: string,
    details: Record<string, string> = {},
  ) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.details = details
  }

  /** The server could not be reached (or a proxy reported it unavailable). */
  get isConnectionError(): boolean {
    return this.code === 'network_error' || this.code === 'unavailable'
  }

  /** 4xx: the request itself is wrong; retrying will not help. */
  get isClientError(): boolean {
    return this.status >= 400 && this.status < 500
  }

  /** 422 with per-field details. */
  get isValidationError(): boolean {
    return this.status === 422 || this.code === 'validation_failed'
  }
}

/** Type guard for ApiError. */
export function isApiError(error: unknown): error is ApiError {
  return error instanceof ApiError
}

/** True when `error` is an ApiError with the given HTTP status. */
export function hasStatus(error: unknown, status: number): boolean {
  return isApiError(error) && error.status === status
}

/** True when `error` is an ApiError with the given code. */
export function hasCode(error: unknown, code: ApiErrorCode): boolean {
  return isApiError(error) && error.code === code
}

/** True when the server could not be reached. */
export function isConnectionError(error: unknown): boolean {
  return isApiError(error) && error.isConnectionError
}

/** True for aborted requests (React Query cancellation, unmounted components). */
export function isAbortError(error: unknown): boolean {
  // Checked by name: DOMException realms differ between fetch implementations.
  return (
    typeof error === 'object' &&
    error !== null &&
    (error as { name?: unknown }).name === 'AbortError'
  )
}

const KNOWN_CODES: ReadonlySet<string> = new Set<ApiErrorCode>([
  'bad_request',
  'validation_failed',
  'unauthorized',
  'mfa_required',
  'forbidden',
  'not_found',
  'conflict',
  'rate_limited',
  'payload_too_large',
  'setup_required',
  'setup_completed',
  'invalid_token',
  'unsupported_protocol',
  'module_disabled',
  'internal',
])

/** Narrows an arbitrary server code; unknown codes degrade to 'internal'. */
export function toErrorCode(code: unknown): ErrorCode {
  return typeof code === 'string' && KNOWN_CODES.has(code) ? (code as ErrorCode) : 'internal'
}
