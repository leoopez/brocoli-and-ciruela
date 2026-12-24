import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { session } from '../api/session'
import { mockApi, renderApp, sampleUser } from '../test/utils'

const authResponse = { user: sampleUser, token: 'bcs_new', expires_at: '2027-01-17T10:00:00Z' }

describe('auth flows', () => {
  it('sends anonymous visitors from /account to login, then back after logging in', async () => {
    const fetchMock = mockApi({
      'POST /v1/auth/login': () => ({ status: 200, body: authResponse }),
      'GET /v1/locations': () => ({ status: 200, body: { data: [] } }),
    })
    const { router } = renderApp('/account')

    expect(await screen.findByRole('heading', { name: 'Log in' })).toBeInTheDocument()
    await userEvent.type(screen.getByLabelText('Email'), 'ana@example.com')
    await userEvent.type(screen.getByLabelText('Password'), 'correct horse')
    await userEvent.click(screen.getByRole('button', { name: 'Log in' }))

    expect(await screen.findByRole('heading', { name: 'Hi, Ana' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/account')
    expect(session.getToken()).toBe('bcs_new')
    // The login response seeds the user: no extra /v1/me call.
    expect(fetchMock.mock.calls.map(([url]) => String(url))).not.toContain('/v1/me')
  })

  it('shows the API message when login fails', async () => {
    mockApi({
      'POST /v1/auth/login': () => ({
        status: 401,
        body: { error: { code: 'invalid_credentials', message: 'email or password is incorrect' } },
      }),
    })
    renderApp('/login')

    await userEvent.type(await screen.findByLabelText('Email'), 'ana@example.com')
    await userEvent.type(screen.getByLabelText('Password'), 'wrong horse')
    await userEvent.click(screen.getByRole('button', { name: 'Log in' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('Email or password is incorrect')
    expect(session.getToken()).toBeNull()
  })

  it('signs up as refuge staff', async () => {
    const fetchMock = mockApi({
      'POST /v1/auth/signup': () => ({ status: 201, body: { ...authResponse, user: { ...sampleUser, role: 'refuge_staff' } } }),
    })
    renderApp('/signup')

    await userEvent.click(await screen.findByLabelText(/supplies for a refuge/))
    await userEvent.type(screen.getByLabelText('Your name'), 'Ana')
    await userEvent.type(screen.getByLabelText('Email'), 'ana@example.com')
    await userEvent.type(screen.getByLabelText('Password'), 'correct horse')
    await userEvent.click(screen.getByRole('button', { name: 'Create account' }))

    expect(await screen.findByText('Refuge staff')).toBeInTheDocument()
    const [, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit]
    expect(JSON.parse(String(init.body))).toEqual({
      email: 'ana@example.com',
      password: 'correct horse',
      display_name: 'Ana',
      role: 'refuge_staff',
    })
  })

  it('restores the session from a stored token', async () => {
    session.setToken('bcs_stored')
    mockApi({ 'GET /v1/me': () => ({ status: 200, body: { user: sampleUser } }) })
    renderApp('/account')

    expect(await screen.findByRole('heading', { name: 'Hi, Ana' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Ana' })).toBeInTheDocument()
  })

  it('drops an expired token and asks to log in', async () => {
    session.setToken('bcs_expired')
    mockApi({
      'GET /v1/me': () => ({ status: 401, body: { error: { code: 'unauthorized', message: 'a valid session token is required' } } }),
    })
    renderApp('/account')

    expect(await screen.findByRole('heading', { name: 'Log in' })).toBeInTheDocument()
    expect(session.getToken()).toBeNull()
  })

  it('logs out', async () => {
    session.setToken('bcs_stored')
    const fetchMock = mockApi({
      'GET /v1/me': () => ({ status: 200, body: { user: sampleUser } }),
      'POST /v1/auth/logout': () => ({ status: 204 }),
    })
    const { router } = renderApp('/account')

    await userEvent.click(await screen.findByRole('button', { name: 'Log out' }))

    await waitFor(() => expect(router.state.location.pathname).toBe('/'))
    expect(session.getToken()).toBeNull()
    expect(screen.getByRole('link', { name: 'Log in' })).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledWith('/v1/auth/logout', expect.objectContaining({ method: 'POST' }))
  })
})
