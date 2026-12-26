import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { session } from '../api/session'
import type { Item, Match, NearbyNeed, PickupLocation } from '../api/types'
import { mockApi, renderApp, sampleUser } from '../test/utils'

// jsdom can't decode images; the tests stand in a shrunk JPEG for each pick.
vi.mock('../lib/photos', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/photos')>()),
  shrinkPhoto: async (file: File) => {
    if (file.type === 'text/plain') throw new Error('not an image')
    return new Blob([`shrunk ${file.name}`], { type: 'image/jpeg' })
  },
}))

const me = { 'GET /v1/me': () => ({ status: 200, body: { user: sampleUser } }) }
const ok = (body: unknown, status = 200) => () => ({ status, body })
const list = (data: unknown[]) => ok({ data })

const home: PickupLocation = {
  id: 'l1', label: 'Home', city: 'Madrid', postal_code: null, lat: 40.441, lng: -3.688, is_default: true,
}
const bed: Item = {
  id: 'i1', category: 'beds', title: 'Medium dog bed', description: null, species: 'dog', size: 'm',
  condition: 'good', quantity: 2, status: 'available', pickup_location_id: 'l1', created_at: '2026-12-20T10:00:00Z',
  photos: [],
}
const need: NearbyNeed = {
  id: 'n1', title: 'Dog beds for winter', description: 'For the outdoor kennels', category: 'beds',
  species: 'dog', size: null, urgency: 'high', still_needed: 5, association_id: 'r1', association_name: 'Sample Refuge',
  distance_m: 2992,
}
const offer: Match = {
  id: 'm1', status: 'proposed', quantity: 2, item_id: 'i1', item_title: 'Medium dog bed', need_id: 'n1',
  need_title: 'Dog beds for winter', association_id: 'r1', association_name: 'Sample Refuge', created_at: '2026-12-21T10:00:00Z',
}

function sent(fetchMock: ReturnType<typeof mockApi>, key: string) {
  const call = fetchMock.mock.calls.find(([url, init]) => `${init?.method ?? 'GET'} ${String(url).split('?')[0]}` === key)
  return call && { url: String(call[0]), body: call[1]?.body ? JSON.parse(String(call[1].body)) : undefined }
}

beforeEach(() => session.setToken('bcs_stored'))

const photoFile = (name: string, type = 'image/jpeg') => new File(['raw bytes'], name, { type })

/** Fills in the required fields of the new item form. */
async function fillItemForm() {
  await userEvent.type(await screen.findByLabelText('What is it?'), 'Medium dog bed')
  await userEvent.selectOptions(await screen.findByLabelText('Category'), 'Beds')
  await userEvent.selectOptions(screen.getByLabelText('Condition'), 'Good')
}

const newItemApi = {
  ...me,
  'GET /v1/locations': list([home]),
  'GET /v1/categories': list([{ id: 'c1', slug: 'beds', name: 'Beds', parent_id: null }]),
  'POST /v1/items': ok(bed, 201),
  'GET /v1/items': list([bed]),
  'GET /v1/matches': list([]),
  'GET /v1/needs/nearby': list([need]),
}

describe('my items', () => {
  it('lists items with their offers', async () => {
    const toy: Item = { ...bed, id: 'i2', title: 'Ball', category: 'toys', size: null, quantity: 1 }
    mockApi({ ...me, 'GET /v1/items': list([bed, toy]), 'GET /v1/matches': list([offer]) })
    renderApp('/items')

    const rows = await screen.findAllByRole('listitem')
    expect(rows[0]).toHaveTextContent('Medium dog bed')
    expect(rows[0]).toHaveTextContent('Dog · Medium · Good · 2 items')
    expect(rows[0]).toHaveTextContent('Offered to Sample Refuge: waiting for the association')
    expect(within(rows[0]).queryByRole('link', { name: 'Offer to an association' })).not.toBeInTheDocument()
    expect(within(rows[1]).getByRole('link', { name: 'Offer to an association' })).toHaveAttribute('href', '/items/i2/offer')
  })

  it("shows each item's first photo", async () => {
    const photos = [{ id: 'p1', url: '/v1/photos/a.jpg' }, { id: 'p2', url: '/v1/photos/b.jpg' }]
    mockApi({ ...me, 'GET /v1/items': list([{ ...bed, photos }]), 'GET /v1/matches': list([]) })
    const { container } = renderApp('/items')

    await screen.findByText('Medium dog bed')
    const images = container.querySelectorAll('.item-list img')
    expect(images).toHaveLength(1)
    expect(images[0]).toHaveAttribute('src', '/v1/photos/a.jpg')
  })

  it('is in the menu for owners', async () => {
    mockApi({ ...me, 'GET /v1/items': list([]), 'GET /v1/matches': list([]) })
    renderApp('/')
    await userEvent.click(await screen.findByRole('link', { name: 'My items' }))
    expect(await screen.findByText(/haven't listed anything yet/)).toBeInTheDocument()
  })
})

describe('listing an item', () => {
  it('saves a pickup location first, from the browser', async () => {
    Object.defineProperty(navigator, 'geolocation', {
      configurable: true,
      value: { getCurrentPosition: (ok: PositionCallback) => ok({ coords: { latitude: 40.44123, longitude: -3.68877 } } as GeolocationPosition) },
    })
    let locations: PickupLocation[] = []
    const fetchMock = mockApi({
      ...me,
      'GET /v1/locations': () => ({ status: 200, body: { data: locations } }),
      'POST /v1/locations': () => {
        locations = [home]
        return { status: 201, body: home }
      },
      'GET /v1/categories': list([]),
    })
    renderApp('/items/new')

    await userEvent.type(await screen.findByLabelText(/City/), 'Madrid')
    await userEvent.click(screen.getByRole('button', { name: 'Use my current location' }))

    expect(await screen.findByText('Picked up from Home, Madrid.')).toBeInTheDocument()
    expect(sent(fetchMock, 'POST /v1/locations')?.body).toEqual({
      label: 'Home', city: 'Madrid', lat: 40.441, lng: -3.689, is_default: true,
    })
  })

  it('creates the item, then shows where to offer it', async () => {
    const fetchMock = mockApi({
      ...me,
      'GET /v1/locations': list([home]),
      'GET /v1/categories': list([{ id: 'c1', slug: 'beds', name: 'Beds', parent_id: null }]),
      'POST /v1/items': ok(bed, 201),
      'GET /v1/items': list([bed]),
      'GET /v1/matches': list([]),
      'GET /v1/needs/nearby': list([need]),
    })
    const { router } = renderApp('/items/new')

    await userEvent.type(await screen.findByLabelText('What is it?'), 'Medium dog bed')
    await userEvent.selectOptions(await screen.findByLabelText('Category'), 'Beds')
    await userEvent.selectOptions(screen.getByLabelText('For'), 'Dog')
    await userEvent.selectOptions(screen.getByLabelText('Condition'), 'Good')
    await userEvent.selectOptions(screen.getByLabelText('Size'), 'Medium')
    await userEvent.clear(screen.getByLabelText('How many'))
    await userEvent.type(screen.getByLabelText('How many'), '2')
    await userEvent.click(screen.getByRole('button', { name: 'List item' }))

    expect(await screen.findByText('Dog beds for winter')).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/items/i1/offer')
    expect(sent(fetchMock, 'POST /v1/items')?.body).toEqual({
      category: 'beds', title: 'Medium dog bed', species: 'dog', condition: 'good', size: 'm', quantity: 2,
    })
  })
})

describe('item photos', () => {
  beforeEach(() => {
    let n = 0
    vi.stubGlobal('URL', Object.assign(URL, { createObjectURL: () => `blob:preview-${n++}`, revokeObjectURL: () => {} }))
  })

  it('uploads the chosen photos after creating the item, in order', async () => {
    const fetchMock = mockApi({
      ...newItemApi,
      'POST /v1/items/i1/photos': ok({ id: 'p1', url: '/v1/photos/x.jpg' }, 201),
    })
    const { router } = renderApp('/items/new')

    await fillItemForm()
    const picker = screen.getByLabelText(/Photos/)
    await userEvent.upload(picker, [photoFile('front.jpg'), photoFile('side.jpg'), photoFile('back.jpg')])
    expect(await screen.findByAltText('Photo 3: back.jpg')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Remove side.jpg' }))
    expect(screen.getAllByRole('img').map((img) => img.getAttribute('alt'))).toEqual([
      'Photo 1: front.jpg', 'Photo 2: back.jpg',
    ])

    await userEvent.click(screen.getByRole('button', { name: 'List item' }))
    expect(await screen.findByText('Dog beds for winter')).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/items/i1/offer')

    const calls = fetchMock.mock.calls.filter(([url]) => String(url) === '/v1/items/i1/photos')
    const sentPhotos = await Promise.all(calls.map(([, init]) => ((init!.body as FormData).get('photo') as Blob).text()))
    expect(sentPhotos).toEqual(['shrunk front.jpg', 'shrunk back.jpg'])
    expect(calls[0][1]!.headers).not.toHaveProperty('Content-Type')
    const order = fetchMock.mock.calls.map(([url, init]) => `${init?.method ?? 'GET'} ${String(url)}`)
    expect(order.indexOf('POST /v1/items')).toBeLessThan(order.indexOf('POST /v1/items/i1/photos'))
  })

  it("says which files aren't photos, and keeps to five", async () => {
    mockApi(newItemApi)
    renderApp('/items/new')

    const picker = await screen.findByLabelText(/Photos/)
    await userEvent.upload(picker, [photoFile('notes.txt', 'text/plain')], { applyAccept: false })
    expect(await screen.findByRole('alert')).toHaveTextContent("notes.txt couldn't be read as a photo")

    await userEvent.upload(picker, ['1', '2', '3', '4', '5', '6'].map((n) => photoFile(`${n}.jpg`)))
    expect(await screen.findByRole('alert')).toHaveTextContent('only the first 5 were added')
    expect(screen.getAllByRole('img')).toHaveLength(5)
    expect(picker).toBeDisabled()
  })

  it('keeps the item when a photo fails to upload, and says so', async () => {
    mockApi({
      ...newItemApi,
      'POST /v1/items/i1/photos': ok({ error: { code: 'invalid_photo', message: 'photo must be a JPEG or PNG image' } }, 422),
    })
    const { router } = renderApp('/items/new')

    await fillItemForm()
    await userEvent.upload(screen.getByLabelText(/Photos/), photoFile('front.jpg'))
    await screen.findByAltText('Photo 1: front.jpg')
    await userEvent.click(screen.getByRole('button', { name: 'List item' }))

    expect(await screen.findByRole('status')).toHaveTextContent("Medium dog bed is listed, but 1 photo couldn't be uploaded.")
    expect(router.state.location.pathname).toBe('/items')
  })
})

describe('offering an item', () => {
  it('offers it to an association that needs it', async () => {
    let matches: Match[] = []
    const fetchMock = mockApi({
      ...me,
      'GET /v1/items': list([bed]),
      'GET /v1/matches': () => ({ status: 200, body: { data: matches } }),
      'GET /v1/locations': list([home]),
      'GET /v1/needs/nearby': list([need]),
      'POST /v1/matches': () => {
        matches = [offer]
        return { status: 201, body: offer }
      },
    })
    const { router } = renderApp('/items/i1/offer')

    await userEvent.click(await screen.findByRole('button', { name: 'Offer 2 to Sample Refuge: Dog beds for winter' }))

    expect(await screen.findByRole('status')).toHaveTextContent('Your offer was sent to Sample Refuge')
    expect(router.state.location.pathname).toBe('/items')
    expect(sent(fetchMock, 'POST /v1/matches')?.body).toEqual({ item_id: 'i1', need_id: 'n1' })
    const search = new URL(sent(fetchMock, 'GET /v1/needs/nearby')!.url, 'http://x').searchParams
    expect(Object.fromEntries(search)).toMatchObject({ category: 'beds', species: 'dog', size: 'm', lat: '40.441' })
  })

  it('leaves out needs an unsized item would be refused for', async () => {
    const unsized = { ...bed, size: null }
    mockApi({
      ...me,
      'GET /v1/items': list([unsized]),
      'GET /v1/matches': list([]),
      'GET /v1/locations': list([home]),
      'GET /v1/needs/nearby': list([{ ...need, id: 'n2', title: 'Large beds', size: 'l' }, need]),
    })
    renderApp('/items/i1/offer')

    expect(await screen.findByText('Dog beds for winter')).toBeInTheDocument()
    expect(screen.queryByText('Large beds')).not.toBeInTheDocument()
  })

  it('shows why an offer was refused', async () => {
    mockApi({
      ...me,
      'GET /v1/items': list([bed]),
      'GET /v1/matches': list([]),
      'GET /v1/locations': list([home]),
      'GET /v1/needs/nearby': list([need]),
      'POST /v1/matches': ok({ error: { code: 'need_closed', message: 'the need no longer accepts offers' } }, 409),
    })
    renderApp('/items/i1/offer')

    await userEvent.click(await screen.findByRole('button', { name: /Offer 2/ }))
    expect(await screen.findByRole('alert')).toHaveTextContent('The need no longer accepts offers')
  })

  it("doesn't offer an item twice", async () => {
    mockApi({
      ...me,
      'GET /v1/items': list([bed]),
      'GET /v1/matches': list([offer]),
      'GET /v1/locations': list([home]),
    })
    renderApp('/items/i1/offer')
    expect(await screen.findByText('This item is already offered to Sample Refuge.')).toBeInTheDocument()
    expect(screen.queryByRole('button')).not.toBeInTheDocument()
  })
})
