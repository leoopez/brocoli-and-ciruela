import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { session } from '../api/session'
import type { Association, GeocodedPlace } from '../api/types'
import { mockApi, renderApp, sampleUser } from '../test/utils'

const lucia = {
  ...sampleUser,
  id: 'u2',
  display_name: 'Lucía',
  role: 'association' as const,
}
const sam = {
  ...sampleUser,
  id: 'u3',
  display_name: 'Sam',
  role: 'staff' as const,
}
const meAs = (user: typeof sampleUser | typeof lucia | typeof sam) => ({
  'GET /v1/me': () => ({ status: 200, body: { user } }),
})

const colima: GeocodedPlace = {
  name: 'Calle Colima 100, Roma Norte, Ciudad de México', city: 'Ciudad de México', postal_code: '06700',
  lat: 19.419, lng: -99.162,
} // prettier-ignore

const pending: Association = {
  id: 'a1', name: 'Patitas Unidas', legal_name: 'Patitas Unidas A.C.', tax_id: 'PUA123456AB1', description: null,
  website: null, contact_email: null, contact_phone: null, address_line: colima.name, city: colima.city,
  region: null, postal_code: '06700', country: 'MX', lat: colima.lat, lng: colima.lng, status: 'pending',
  review_note: null, reviewed_at: null, created_at: '2026-12-24T10:00:00Z', account_email: 'lucia@example.com',
  account_name: 'Lucía',
} // prettier-ignore

const noAssociation = () => ({
  status: 404,
  body: {
    error: {
      code: 'no_association',
      message: 'this account has not registered its association yet',
    },
  },
})

function body(fetchMock: ReturnType<typeof mockApi>, key: string) {
  const call = fetchMock.mock.calls.find(
    ([url, init]) => `${init?.method ?? 'GET'} ${String(url).split('?')[0]}` === key,
  )
  return call?.[1]?.body ? JSON.parse(String(call[1].body)) : undefined
}

describe('association sign-up', () => {
  it('creates the account, then registers the association for review', async () => {
    const fetchMock = mockApi({
      'POST /v1/auth/signup/association': () => ({
        status: 201,
        body: {
          user: lucia,
          token: 'bcs_new',
          expires_at: '2027-01-24T10:00:00Z',
        },
      }),
      'GET /v1/associations/mine': noAssociation,
      'GET /v1/geocode': () => ({ status: 200, body: { data: [colima] } }),
      'POST /v1/associations': () => ({ status: 201, body: pending }),
    })
    const { router } = renderApp('/associations/signup')

    await userEvent.type(await screen.findByLabelText('Your name'), 'Lucía')
    await userEvent.type(screen.getByLabelText('Email'), 'lucia@example.com')
    await userEvent.type(screen.getByLabelText('Password'), 'correct horse')
    await userEvent.click(screen.getByRole('button', { name: 'Continue' }))

    expect(
      await screen.findByRole('heading', {
        name: 'Tell us about your association',
      }),
    ).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/association')
    expect(body(fetchMock, 'POST /v1/auth/signup/association')).toEqual({
      email: 'lucia@example.com',
      password: 'correct horse',
      display_name: 'Lucía',
    })

    await userEvent.type(screen.getByLabelText('Name'), 'Patitas Unidas')
    await userEvent.type(screen.getByLabelText(/Legal name/), 'Patitas Unidas A.C.')
    await userEvent.type(screen.getByLabelText(/RFC/), 'PUA123456AB1')

    // The address is required, and Enter in its box searches instead of sending.
    await userEvent.click(screen.getByRole('button', { name: 'Send for review' }))
    expect(await screen.findByRole('alert')).toHaveTextContent("Find and pick the association's address.")
    await userEvent.type(screen.getByLabelText('Search your address'), 'Colima 100{Enter}')
    await userEvent.click(await screen.findByLabelText(colima.name))
    await userEvent.click(screen.getByRole('button', { name: 'Send for review' }))

    expect(await screen.findByText(/We're reviewing your association/)).toBeInTheDocument()
    expect(screen.getByText('Waiting for review')).toBeInTheDocument()
    expect(body(fetchMock, 'POST /v1/associations')).toMatchObject({
      name: 'Patitas Unidas',
      legal_name: 'Patitas Unidas A.C.',
      tax_id: 'PUA123456AB1',
      address_line: colima.name,
      city: 'Ciudad de México',
      postal_code: '06700',
      country: 'MX',
      lat: 19.419,
      lng: -99.162,
    })
  })

  it('shows why staff asked for changes, and sends the edit back for review', async () => {
    session.setToken('bcs_lucia')
    const rejected = {
      ...pending,
      status: 'rejected' as const,
      review_note: 'Falta el RFC',
    }
    const fetchMock = mockApi({
      ...meAs(lucia),
      'GET /v1/associations/mine': () => ({ status: 200, body: rejected }),
      'PUT /v1/associations/mine': () => ({
        status: 200,
        body: { ...pending, name: 'Patas Unidas' },
      }),
    })
    renderApp('/association')

    expect(await screen.findByRole('alert')).toHaveTextContent('Falta el RFC')
    await userEvent.click(screen.getByRole('button', { name: 'Edit and send again' }))
    const name = screen.getByLabelText('Name')
    await userEvent.clear(name)
    await userEvent.type(name, 'Patas Unidas')
    await userEvent.click(screen.getByRole('button', { name: 'Send for review again' }))

    expect(await screen.findByRole('heading', { name: 'Patas Unidas' })).toBeInTheDocument()
    // The saved address is kept when no new one is searched.
    expect(body(fetchMock, 'PUT /v1/associations/mine')).toMatchObject({
      name: 'Patas Unidas',
      lat: 19.419,
      lng: -99.162,
    })
  })

  it('takes an association that logs in to its own page', async () => {
    mockApi({
      'POST /v1/auth/login': () => ({
        status: 200,
        body: {
          user: lucia,
          token: 'bcs_l',
          expires_at: '2027-01-24T10:00:00Z',
        },
      }),
      'GET /v1/associations/mine': () => ({ status: 200, body: pending }),
    })
    const { router } = renderApp('/login')

    await userEvent.type(await screen.findByLabelText('Email'), 'lucia@example.com')
    await userEvent.type(screen.getByLabelText('Password'), 'correct horse')
    await userEvent.click(screen.getByRole('button', { name: 'Log in' }))

    expect(await screen.findByRole('heading', { name: 'Patitas Unidas' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/association')
    expect(screen.queryByRole('link', { name: 'My items' })).not.toBeInTheDocument()
  })

  it("keeps an association off members' pages", async () => {
    session.setToken('bcs_lucia')
    mockApi({
      ...meAs(lucia),
      'GET /v1/associations/mine': () => ({ status: 200, body: pending }),
    })
    const { router } = renderApp('/items/new')

    expect(await screen.findByRole('heading', { name: 'Patitas Unidas' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/association')
  })
})

describe('staff review', () => {
  it('asks for changes only with a note, and verifies', async () => {
    session.setToken('bcs_sam')
    const fetchMock = mockApi({
      ...meAs(sam),
      'GET /v1/staff/associations': () => ({
        status: 200,
        body: { data: [pending] },
      }),
      'POST /v1/staff/associations/a1/review': () => ({
        status: 200,
        body: { ...pending, status: 'verified' },
      }),
    })
    renderApp('/staff')

    const card = within(await screen.findByRole('article', { name: 'Patitas Unidas' }))
    expect(card.getByText('Lucía · lucia@example.com')).toBeInTheDocument()
    expect(card.getByText('PUA123456AB1')).toBeInTheDocument()

    await userEvent.click(card.getByRole('button', { name: 'Ask for changes Patitas Unidas' }))
    expect(card.getByRole('alert')).toHaveTextContent('Write a note')
    expect(body(fetchMock, 'POST /v1/staff/associations/a1/review')).toBeUndefined()

    await userEvent.click(card.getByRole('button', { name: 'Verify Patitas Unidas' }))
    await screen.findByRole('article', { name: 'Patitas Unidas' })
    expect(body(fetchMock, 'POST /v1/staff/associations/a1/review')).toEqual({
      status: 'verified',
      note: '',
    })
    const listUrl = String(fetchMock.mock.calls.find(([url]) => String(url).startsWith('/v1/staff'))?.[0])
    expect(new URL(listUrl, 'http://x').searchParams.get('status')).toBe('pending')
  })

  it('keeps members out', async () => {
    session.setToken('bcs_ana')
    mockApi({
      ...meAs(sampleUser),
      'GET /v1/locations': () => ({ status: 200, body: { data: [] } }),
    })
    const { router } = renderApp('/staff')

    expect(await screen.findByRole('heading', { name: 'Hi, Ana' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/account')
  })
})
