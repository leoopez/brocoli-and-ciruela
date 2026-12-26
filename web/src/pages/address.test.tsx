import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it } from 'vitest'
import { session } from '../api/session'
import type { GeocodedPlace, PickupLocation } from '../api/types'
import { mockApi, renderApp, sampleUser } from '../test/utils'

const me = { 'GET /v1/me': () => ({ status: 200, body: { user: sampleUser } }) }
const list = (data: unknown[]) => () => ({ status: 200, body: { data } })

const serrano: GeocodedPlace = {
  name: 'Calle de Serrano 1, Madrid, España', city: 'Madrid', postal_code: '28001', lat: 40.421, lng: -3.688,
}
const home: PickupLocation = {
  id: 'l1', label: 'Home', city: 'Madrid', postal_code: '28001', lat: 40.421, lng: -3.688, is_default: true,
}

function blockLocation() {
  Object.defineProperty(navigator, 'geolocation', {
    configurable: true,
    value: {
      getCurrentPosition: (_ok: PositionCallback, fail: PositionErrorCallback) =>
        fail({ code: 1, message: 'denied' } as GeolocationPositionError),
    },
  })
}

function requests(fetchMock: ReturnType<typeof mockApi>, key: string) {
  return fetchMock.mock.calls
    .filter(([url, init]) => `${init?.method ?? 'GET'} ${String(url).split('?')[0]}` === key)
    .map(([url, init]) => ({ url: String(url), body: init?.body ? JSON.parse(String(init.body)) : undefined }))
}

beforeEach(() => {
  session.setToken('bcs_stored')
  blockLocation()
})

describe('a default address without location access', () => {
  it('is found from a typed address and saved before the first item', async () => {
    let locations: PickupLocation[] = []
    const fetchMock = mockApi({
      ...me,
      'GET /v1/locations': () => ({ status: 200, body: { data: locations } }),
      'GET /v1/geocode': list([serrano, { ...serrano, name: 'Calle de Serrano 1, Jaén', city: 'Jaén', lat: 37.7 }]),
      'POST /v1/locations': () => {
        locations = [home]
        return { status: 201, body: home }
      },
      'GET /v1/categories': list([]),
    })
    renderApp('/items/new')

    await userEvent.click(await screen.findByRole('button', { name: 'Use my current location' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('You can type your address below instead.')

    await userEvent.type(screen.getByLabelText('Or type your address'), 'Serrano 1')
    await userEvent.click(screen.getByRole('button', { name: 'Find address' }))
    // The best match is picked; the owner can choose another.
    expect(await screen.findByLabelText('Calle de Serrano 1, Madrid, España')).toBeChecked()
    await userEvent.click(screen.getByRole('button', { name: 'Save this address' }))

    expect(await screen.findByText('Picked up from Home, Madrid.')).toBeInTheDocument()
    expect(requests(fetchMock, 'GET /v1/geocode')[0].url).toBe('/v1/geocode?q=Serrano+1')
    expect(requests(fetchMock, 'POST /v1/locations')[0].body).toEqual({
      label: 'Home', city: 'Madrid', postal_code: '28001', lat: 40.421, lng: -3.688, is_default: true,
    })
  })

  it('says when an address is not found', async () => {
    mockApi({ ...me, 'GET /v1/locations': list([]), 'GET /v1/geocode': list([]) })
    renderApp('/items/new')

    await userEvent.type(await screen.findByLabelText('Or type your address'), 'nowhere at all')
    await userEvent.click(screen.getByRole('button', { name: 'Find address' }))
    expect(await screen.findByText(/couldn't find that address/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Save this address' })).not.toBeInTheDocument()
  })

  it('is shown on the account page, and can be changed', async () => {
    mockApi({ ...me, 'GET /v1/locations': list([home]), 'GET /v1/gold-memberships': list([]) })
    renderApp('/account')

    expect(await screen.findByText('Default address')).toBeInTheDocument()
    expect(screen.getByText(/Home, Madrid/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Change' }))
    expect(screen.getByRole('heading', { name: 'Change your default address' })).toBeInTheDocument()
  })
})

describe('associations near you without location access', () => {
  it('are searched from the saved address', async () => {
    const fetchMock = mockApi({
      ...me,
      'GET /v1/locations': list([home]),
      'GET /v1/associations/nearby': list([]),
      'GET /v1/listings/nearby': list([]),
    })
    renderApp('/')

    await userEvent.click(await screen.findByRole('button', { name: 'Use my location' }))

    expect(await screen.findByText('Near your address “Home”, Madrid.')).toBeInTheDocument()
    expect(await screen.findByText('No associations within 15 km yet.')).toBeInTheDocument()
    const url = new URL(requests(fetchMock, 'GET /v1/associations/nearby')[0].url, 'http://x')
    expect([url.searchParams.get('lat'), url.searchParams.get('lng')]).toEqual(['40.421', '-3.688'])
  })

  it('point owners without one to the account page', async () => {
    mockApi({ ...me, 'GET /v1/locations': list([]) })
    renderApp('/')

    await userEvent.click(await screen.findByRole('button', { name: 'Use my location' }))
    expect(await screen.findByRole('link', { name: 'add a default address' })).toHaveAttribute('href', '/account')
  })
})
