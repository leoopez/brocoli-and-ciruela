import { session } from './session'

// Empty means same origin: in development Vite proxies /v1 to the Go API.
const BASE_URL = import.meta.env.VITE_API_URL ?? ''

/** An error response from the API, or a network failure (status 0). */
export class ApiError extends Error {
  readonly status: number
  readonly code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

interface RequestOptions {
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  body?: unknown
  signal?: AbortSignal
}

export async function api<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const headers: Record<string, string> = { Accept: 'application/json' }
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
    throw new ApiError(0, 'network_error', 'Could not reach the server. Check your connection and try again.')
  }

  if (res.status === 204) return undefined as T
  const data: unknown = await res.json().catch(() => null)

  if (!res.ok) {
    const error = (data as { error?: { code?: string; message?: string } } | null)?.error
    const code = error?.code ?? 'http_error'
    // The token was rejected (expired, logged out elsewhere): forget it.
    if (code === 'unauthorized') session.clear()
    throw new ApiError(res.status, code, error?.message ?? `Request failed (${res.status})`)
  }
  return data as T
}
