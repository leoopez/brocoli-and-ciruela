import { session } from './session'

// Empty means same origin: in development Vite proxies /v1 to the Go API.
const BASE_URL = import.meta.env.VITE_API_URL ?? ''

/**
 * An error response from the API, or a network failure (status 0). `traceId`
 * finds the request in the API's and the assistant's logs.
 */
export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly traceId?: string

  constructor(status: number, code: string, message: string, traceId?: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.traceId = traceId
  }
}

function randomHex(bytes: number): string {
  return Array.from(crypto.getRandomValues(new Uint8Array(bytes)), (b) => b.toString(16).padStart(2, '0')).join('')
}

/**
 * A W3C traceparent header that starts a trace. The API and the assistant log
 * every step of the request under its trace id.
 */
export function newTraceparent(): { traceId: string; header: string } {
  const traceId = randomHex(16)
  return { traceId, header: `00-${traceId}-${randomHex(8)}-01` }
}

interface RequestOptions {
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  body?: unknown
  signal?: AbortSignal
}

export async function api<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const trace = newTraceparent()
  const headers: Record<string, string> = { Accept: 'application/json', traceparent: trace.header }
  if (options.body !== undefined) headers['Content-Type'] = 'application/json'
  const token = session.getToken()
  if (token) headers.Authorization = `Bearer ${token}`

  let res: Response
  try {
    res = await fetch(BASE_URL + path, {
      method: options.method ?? 'GET',
      headers,
      body: options.body === undefined ? undefined : JSON.stringify(options.body),
      signal: options.signal,
    })
  } catch (err) {
    if (options.signal?.aborted) throw err
    throw new ApiError(
      0,
      'network_error',
      'Could not reach the server. Check your connection and try again.',
      trace.traceId,
    )
  }

  if (res.status === 204) return undefined as T
  const data: unknown = await res.json().catch(() => null)

  if (!res.ok) {
    const error = (data as { error?: { code?: string; message?: string } } | null)?.error
    const code = error?.code ?? 'http_error'
    // The token was rejected (expired, logged out elsewhere): forget it.
    if (code === 'unauthorized') session.clear()
    throw new ApiError(res.status, code, error?.message ?? `Request failed (${res.status})`, trace.traceId)
  }
  return data as T
}
