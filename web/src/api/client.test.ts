import { describe, expect, it, vi } from 'vitest'
import { api, ApiError } from './client'
import { session } from './session'

function respond(status: number, body?: unknown) {
  const fetchMock = vi.fn(async () =>
    new Response(body === undefined ? null : JSON.stringify(body), { status }),
  )
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

describe('api', () => {
  it('sends the session token and JSON body', async () => {
    session.setToken('bcs_abc')
    const fetchMock = respond(200, { ok: true })

    await expect(api('/v1/x', { method: 'POST', body: { a: 1 } })).resolves.toEqual({ ok: true })

    const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit]
    expect(url).toBe('/v1/x')
    expect(init.body).toBe('{"a":1}')
    expect(init.headers).toMatchObject({ Authorization: 'Bearer bcs_abc', 'Content-Type': 'application/json' })
  })

  it('starts a trace for each request', async () => {
    const fetchMock = respond(500, { error: { code: 'internal', message: 'boom' } })
    const err = await api('/v1/x').catch((e: unknown) => e)
    await api('/v1/x').catch(() => {})

    const sent = fetchMock.mock.calls.map(
      (call) => ((call as unknown as [string, RequestInit])[1].headers as Record<string, string>).traceparent,
    )
    expect(sent[0]).toMatch(/^00-[0-9a-f]{32}-[0-9a-f]{16}-01$/)
    expect(sent[0].slice(3, 35)).not.toBe(sent[1].slice(3, 35))
    expect(err).toMatchObject({ traceId: sent[0].slice(3, 35) })
  })

  it('omits Authorization when logged out', async () => {
    const fetchMock = respond(200, {})
    await api('/v1/x')
    const [, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit]
    expect(init.headers).not.toHaveProperty('Authorization')
  })

  it('turns API errors into ApiError', async () => {
    respond(409, { error: { code: 'email_taken', message: 'an account with this email already exists' } })
    const err = await api('/v1/x').catch((e: unknown) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect(err).toMatchObject({ status: 409, code: 'email_taken', message: 'an account with this email already exists' })
  })

  it('handles error responses that are not JSON', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response('Bad gateway', { status: 502 })))
    await expect(api('/v1/x')).rejects.toMatchObject({ status: 502, code: 'http_error' })
  })

  it('reports network failures as status 0', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => Promise.reject(new TypeError('Failed to fetch'))))
    await expect(api('/v1/x')).rejects.toMatchObject({ status: 0, code: 'network_error' })
  })

  it('returns undefined for 204', async () => {
    respond(204)
    await expect(api('/v1/x', { method: 'POST' })).resolves.toBeUndefined()
  })

  it('forgets a rejected token, but not on other 401s', async () => {
    session.setToken('bcs_old')
    respond(401, { error: { code: 'invalid_credentials', message: 'nope' } })
    await api('/v1/auth/login').catch(() => {})
    expect(session.getToken()).toBe('bcs_old')

    respond(401, { error: { code: 'unauthorized', message: 'a valid session token is required' } })
    await api('/v1/me').catch(() => {})
    expect(session.getToken()).toBeNull()
  })
})
