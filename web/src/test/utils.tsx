import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { vi } from 'vitest'
import { AuthProvider } from '../auth/AuthProvider'
import { routes } from '../routes'

type Handler = (init: RequestInit & { url: string }) => { status: number; body?: unknown }

/**
 * Replaces fetch with a table of "METHOD /path" → handler. Unlisted calls
 * fail the test loudly. Returns the mock so tests can inspect calls.
 */
export function mockApi(handlers: Record<string, Handler>) {
  const fetchMock = vi.fn(async (input: RequestInfo | URL, init: RequestInit = {}) => {
    const url = String(input)
    const key = `${init.method ?? 'GET'} ${url.split('?')[0]}`
    const handler = handlers[key]
    if (!handler) throw new Error(`unexpected request: ${key}`)
    const { status, body } = handler({ ...init, url })
    return new Response(body === undefined ? null : JSON.stringify(body), {
      status,
      headers: { 'Content-Type': 'application/json' },
    })
  })
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

/** Renders the whole app at a path, with fresh caches. */
export function renderApp(path = '/') {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const router = createMemoryRouter(routes, { initialEntries: [path] })
  const result = render(
    <QueryClientProvider client={queryClient}>
      <AuthProvider>
        <RouterProvider router={router} />
      </AuthProvider>
    </QueryClientProvider>,
  )
  return { ...result, router }
}

export const sampleUser = {
  id: 'u1',
  email: 'ana@example.com',
  display_name: 'Ana',
  role: 'member' as const,
  email_verified: false,
  discoverable: false,
  created_at: '2026-12-18T10:00:00Z',
}
