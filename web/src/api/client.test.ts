import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { api } from './client'
import { ApiError, isAbortError } from './errors'
import { setBearerToken, setCsrfToken, setUnauthorizedHandler } from './session'

function jsonResponse(status: number, body: unknown, contentType = 'application/json'): Response {
  return new Response(body === undefined ? null : JSON.stringify(body), {
    status,
    headers: { 'Content-Type': contentType },
  })
}

const fetchMock = vi.fn<typeof fetch>()

beforeEach(() => {
  vi.stubGlobal('fetch', fetchMock)
})

afterEach(() => {
  fetchMock.mockReset()
  vi.unstubAllGlobals()
  setCsrfToken(null)
  setBearerToken(null)
  setUnauthorizedHandler(null)
})

function lastCall(): { url: string; init: RequestInit; headers: Record<string, string> } {
  const call = fetchMock.mock.calls.at(-1)
  if (!call) throw new Error('fetch was not called')
  const [url, init = {}] = call
  const href = typeof url === 'string' ? url : url instanceof URL ? url.href : url.url
  return { url: href, init, headers: (init.headers ?? {}) as Record<string, string> }
}

async function catchError(promise: Promise<unknown>): Promise<unknown> {
  try {
    await promise
  } catch (error) {
    return error
  }
  throw new Error('expected a rejection')
}

describe('api client', () => {
  it('parses JSON and serialises params', async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(200, { items: [], total: 0 }))
    const result = await api.get('/assets', {
      params: { kind: 'server', q: '', tag: undefined, limit: 50 },
    })
    expect(result).toEqual({ items: [], total: 0 })
    const { url, init } = lastCall()
    expect(url).toBe('/api/v1/assets?kind=server&limit=50')
    expect(init.credentials).toBe('same-origin')
    expect(init.method).toBe('GET')
  })

  it('sends JSON bodies and the CSRF token on unsafe methods only', async () => {
    setCsrfToken('csrf-123')
    fetchMock.mockResolvedValueOnce(jsonResponse(200, { id: '1' }))
    await api.post('/subnets', { cidr: '10.0.0.0/24' })
    const post = lastCall()
    expect(post.headers['X-CSRF-Token']).toBe('csrf-123')
    expect(post.headers['Content-Type']).toBe('application/json')
    expect(post.init.body).toBe('{"cidr":"10.0.0.0/24"}')

    fetchMock.mockResolvedValueOnce(jsonResponse(200, {}))
    await api.get('/subnets')
    expect(lastCall().headers['X-CSRF-Token']).toBeUndefined()
  })

  it('uses the bearer token without CSRF in kiosk mode', async () => {
    setCsrfToken('csrf-123')
    setBearerToken('idt_token')
    fetchMock.mockResolvedValueOnce(jsonResponse(200, {}))
    await api.post('/realtime/ticket')
    const { headers } = lastCall()
    expect(headers.Authorization).toBe('Bearer idt_token')
    expect(headers['X-CSRF-Token']).toBeUndefined()
  })

  it('resolves 204 with undefined', async () => {
    fetchMock.mockResolvedValueOnce(new Response(null, { status: 204 }))
    await expect(api.delete('/assets/1')).resolves.toBeUndefined()
  })

  it('maps the error envelope to ApiError', async () => {
    fetchMock.mockResolvedValueOnce(
      jsonResponse(422, {
        error: {
          code: 'validation_failed',
          message: 'Invalid input',
          details: { cidr: 'must be a network' },
        },
      }),
    )
    const error = await catchError(api.post('/subnets', {}))
    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({
      status: 422,
      code: 'validation_failed',
      message: 'Invalid input',
      details: { cidr: 'must be a network' },
    })
    expect((error as ApiError).isValidationError).toBe(true)
  })

  it('degrades unknown codes to internal', async () => {
    fetchMock.mockResolvedValueOnce(
      jsonResponse(500, { error: { code: 'weird', message: 'boom' } }),
    )
    expect(await catchError(api.get('/x'))).toMatchObject({ status: 500, code: 'internal' })
  })

  it('reports a proxy 502 without JSON as unavailable', async () => {
    fetchMock.mockResolvedValueOnce(
      new Response('Bad Gateway', { status: 502, statusText: 'Bad Gateway' }),
    )
    const error = await catchError(api.get('/overview'))
    expect(error).toMatchObject({ status: 502, code: 'unavailable' })
    expect((error as ApiError).isConnectionError).toBe(true)
  })

  it('falls back to a status-based code for non-JSON 4xx', async () => {
    fetchMock.mockResolvedValueOnce(new Response('nope', { status: 429 }))
    expect(await catchError(api.get('/x'))).toMatchObject({ status: 429, code: 'rate_limited' })
  })

  it('maps network failures to network_error', async () => {
    fetchMock.mockRejectedValueOnce(new TypeError('Failed to fetch'))
    const error = await catchError(api.get('/overview'))
    expect(error).toMatchObject({ status: 0, code: 'network_error' })
    expect((error as ApiError).isConnectionError).toBe(true)
  })

  it('rethrows aborts untouched', async () => {
    const abort = new DOMException('The operation was aborted.', 'AbortError')
    fetchMock.mockRejectedValueOnce(abort)
    const error = await catchError(api.get('/overview'))
    expect(error).toBe(abort)
    expect(isAbortError(error)).toBe(true)
  })

  it('reports invalid JSON bodies', async () => {
    fetchMock.mockResolvedValueOnce(
      new Response('{not json', { status: 200, headers: { 'Content-Type': 'application/json' } }),
    )
    expect(await catchError(api.get('/x'))).toMatchObject({ code: 'invalid_response' })
  })

  it('signals a lost session on 401 from data endpoints only', async () => {
    const onUnauthorized = vi.fn()
    setUnauthorizedHandler(onUnauthorized)

    fetchMock.mockResolvedValueOnce(
      jsonResponse(401, { error: { code: 'unauthorized', message: 'no' } }),
    )
    await catchError(api.get('/auth/me'))
    fetchMock.mockResolvedValueOnce(
      jsonResponse(401, { error: { code: 'invalid_token', message: 'no' } }),
    )
    await catchError(api.post('/setup', {}))
    expect(onUnauthorized).not.toHaveBeenCalled()

    fetchMock.mockResolvedValueOnce(
      jsonResponse(401, { error: { code: 'unauthorized', message: 'no' } }),
    )
    await catchError(api.get('/assets'))
    expect(onUnauthorized).toHaveBeenCalledTimes(1)

    fetchMock.mockResolvedValueOnce(
      jsonResponse(403, { error: { code: 'mfa_required', message: 'enrol' } }),
    )
    await catchError(api.get('/assets'))
    expect(onUnauthorized).toHaveBeenCalledTimes(2)

    fetchMock.mockResolvedValueOnce(
      jsonResponse(403, { error: { code: 'forbidden', message: 'no' } }),
    )
    await catchError(api.get('/assets'))
    expect(onUnauthorized).toHaveBeenCalledTimes(2)
  })

  it('supports root endpoints through `base`', async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(200, { status: 'ok' }))
    await api.get('/healthz', { base: '' })
    expect(lastCall().url).toBe('/healthz')
  })
})
