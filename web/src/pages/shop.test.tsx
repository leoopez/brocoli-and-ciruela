import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { session } from '../api/session'
import type { Association, Listing, NearbyListing } from '../api/types'
import { mockApi, renderApp, sampleUser } from '../test/utils'

const lucia = { ...sampleUser, id: 'u2', display_name: 'Lucía', role: 'association' as const }
const list = (data: unknown[]) => () => ({ status: 200, body: { data } })

const verified: Association = {
  id: 'a1', name: 'Refugio Huellitas Roma', legal_name: null, tax_id: null, description: null, website: null,
  contact_email: null, contact_phone: null, address_line: 'Calle Colima 100', city: 'Ciudad de México', region: null,
  postal_code: null, country: 'MX', lat: 19.417, lng: -99.159, status: 'verified', review_note: null,
  reviewed_at: '2026-12-24T10:00:00Z', created_at: '2026-12-20T10:00:00Z', account_email: 'lucia@example.com',
  account_name: 'Lucía',
} // prettier-ignore

const collar: Listing = {
  id: 'l1', category: 'collars', title: 'Collar de cuero', description: null, species: 'dog', size: 'm',
  condition: 'like_new', quantity: 3, price_cents: 4000, currency: 'MXN', status: 'active',
  created_at: '2026-12-24T10:00:00Z', updated_at: '2026-12-24T10:00:00Z',
} // prettier-ignore

function bodies(fetchMock: ReturnType<typeof mockApi>, key: string) {
  return fetchMock.mock.calls
    .filter(([url, init]) => `${init?.method ?? 'GET'} ${String(url).split('?')[0]}` === key)
    .map(([, init]) => JSON.parse(String(init?.body)))
}

describe('association shop', () => {
  it('adds an item, with the price in pesos sent as centavos', async () => {
    session.setToken('bcs_lucia')
    let mine: Listing[] = []
    const fetchMock = mockApi({
      'GET /v1/me': () => ({ status: 200, body: { user: lucia } }),
      'GET /v1/associations/mine': () => ({ status: 200, body: verified }),
      'GET /v1/listings/mine': () => ({ status: 200, body: { data: mine } }),
      'GET /v1/categories': list([{ id: 'c1', slug: 'collars', name: 'Collars', parent_id: null }]),
      'POST /v1/listings': () => {
        mine = [collar]
        return { status: 201, body: collar }
      },
    })
    renderApp('/association')

    expect(await screen.findByText('Your shop is empty.')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Add an item' }))
    const form = within(screen.getByRole('form', { name: 'New shop item' }))
    await userEvent.type(form.getByLabelText('What is it?'), 'Collar de cuero')
    await userEvent.selectOptions(await form.findByLabelText('Category'), 'collars')
    await userEvent.selectOptions(form.getByLabelText('For'), 'dog')
    await userEvent.selectOptions(form.getByLabelText('Condition'), 'like_new')
    await userEvent.selectOptions(form.getByLabelText('Size'), 'm')
    await userEvent.type(form.getByLabelText('Price (MXN)'), '40')
    await userEvent.clear(form.getByLabelText('In stock'))
    await userEvent.type(form.getByLabelText('In stock'), '3')
    await userEvent.click(form.getByRole('button', { name: 'Add to shop' }))

    expect(await screen.findByText('Collar de cuero')).toBeInTheDocument()
    expect(screen.getByText('$40')).toBeInTheDocument()
    expect(screen.getByText(/3 in stock/)).toBeInTheDocument()
    expect(bodies(fetchMock, 'POST /v1/listings')).toEqual([
      {
        category: 'collars',
        title: 'Collar de cuero',
        species: 'dog',
        condition: 'like_new',
        size: 'm',
        quantity: 3,
        price_cents: 4000,
      },
    ])
  })

  it('withdraws an item', async () => {
    session.setToken('bcs_lucia')
    let mine = [collar]
    const fetchMock = mockApi({
      'GET /v1/me': () => ({ status: 200, body: { user: lucia } }),
      'GET /v1/associations/mine': () => ({ status: 200, body: verified }),
      'GET /v1/listings/mine': () => ({ status: 200, body: { data: mine } }),
      'GET /v1/categories': list([{ id: 'c1', slug: 'collars', name: 'Collars', parent_id: null }]),
      'PUT /v1/listings/l1': () => {
        mine = [{ ...collar, status: 'withdrawn' }]
        return { status: 200, body: mine[0] }
      },
    })
    renderApp('/association')

    await userEvent.click(await screen.findByRole('button', { name: 'Edit Collar de cuero' }))
    const form = within(screen.getByRole('form', { name: 'Edit Collar de cuero' }))
    await form.findByRole('option', { name: 'Collars' })
    await userEvent.selectOptions(form.getByLabelText('Shown in the shop'), 'withdrawn')
    await userEvent.click(form.getByRole('button', { name: 'Save' }))

    expect(await screen.findByText(/Withdrawn/)).toBeInTheDocument()
    expect(bodies(fetchMock, 'PUT /v1/listings/l1')[0]).toMatchObject({
      status: 'withdrawn',
      price_cents: 4000,
      quantity: 3,
    })
  })

  it("isn't offered before the association is verified", async () => {
    session.setToken('bcs_lucia')
    mockApi({
      'GET /v1/me': () => ({ status: 200, body: { user: lucia } }),
      'GET /v1/associations/mine': () => ({ status: 200, body: { ...verified, status: 'pending' } }),
    })
    renderApp('/association')

    expect(await screen.findByText(/We're reviewing your association/)).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Your shop' })).not.toBeInTheDocument()
  })
})

describe('shops near you', () => {
  it('lists nearby items with their price; buying is not available yet', async () => {
    const item: NearbyListing = {
      id: 'l1', category: 'collars', title: 'Collar de cuero', description: 'Casi sin uso.', species: 'dog',
      size: 'm', condition: 'like_new', quantity: 3, price_cents: 4000, currency: 'MXN', association_id: 'a1',
      association_name: 'Refugio Huellitas Roma', distance_m: 385,
    } // prettier-ignore
    const freeBall = { ...item, id: 'l2', title: 'Pelota', description: null, size: null, price_cents: 0 }
    Object.defineProperty(navigator, 'geolocation', {
      configurable: true,
      value: {
        getCurrentPosition: (ok: PositionCallback) =>
          ok({ coords: { latitude: 19.419, longitude: -99.162 } } as GeolocationPosition),
      },
    })
    mockApi({ 'GET /v1/associations/nearby': list([]), 'GET /v1/listings/nearby': list([item, freeBall]) })
    renderApp('/')

    await userEvent.click(await screen.findByRole('button', { name: 'Use my location' }))

    const shop = within(await screen.findByRole('list', { name: "From associations' shops" }))
    const [collarRow, ballRow] = shop.getAllByRole('listitem')
    expect(collarRow).toHaveTextContent('Collar de cuero')
    expect(collarRow).toHaveTextContent('Like new · Medium · Refugio Huellitas Roma, 390 m')
    expect(collarRow).toHaveTextContent('$40')
    expect(ballRow).toHaveTextContent('Free')
    expect(within(collarRow).getByRole('button', { name: 'Buy Collar de cuero, coming soon' })).toBeDisabled()
  })
})
