import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it } from 'vitest'
import { session } from '../api/session'
import type { Association, Friend, GoldMember, GoldMembership, NearbyAssociation } from '../api/types'
import { mockApi, renderApp, sampleUser } from '../test/utils'

const ok = (body: unknown, status = 200) => () => ({ status, body })
const list = (data: unknown[]) => ok({ data })
const meAs = (user: object) => ({ 'GET /v1/me': ok({ user }) })
const member = meAs(sampleUser)

function sent(fetchMock: ReturnType<typeof mockApi>, key: string) {
  return fetchMock.mock.calls
    .filter(([url, init]) => `${init?.method ?? 'GET'} ${String(url).split('?')[0]}` === key)
    .map(([, init]) => (init?.body ? JSON.parse(String(init.body)) : undefined))
}

beforeEach(() => session.setToken('bcs_stored'))

const friend = (over: Partial<Friend>): Friend => ({
  user_id: 'u9', display_name: 'Ben', status: 'friends', since: '2026-12-20T10:00:00Z', ...over,
}) // prettier-ignore

describe('friends', () => {
  it('lists requests to answer, friends, and requests sent', async () => {
    let friends = [
      friend({ user_id: 'u7', display_name: 'Cy', status: 'incoming' }),
      friend({}),
      friend({ user_id: 'u8', display_name: 'Dee', status: 'outgoing' }),
    ]
    const fetchMock = mockApi({
      ...member,
      'GET /v1/friends': () => ({ status: 200, body: { data: friends } }),
      'POST /v1/friends/u7/accept': () => {
        friends = friends.map((f) => (f.user_id === 'u7' ? { ...f, status: 'friends' as const } : f))
        return { status: 200, body: friends[0] }
      },
      'DELETE /v1/friends/u8': () => {
        friends = friends.filter((f) => f.user_id !== 'u8')
        return { status: 204 }
      },
    })
    renderApp('/friends')

    const asking = await screen.findByRole('list', { name: 'Asking to be your friend' })
    expect(asking).toHaveTextContent('Cy')
    expect(screen.getByRole('list', { name: 'Your friends' })).toHaveTextContent('Ben')
    expect(screen.getByRole('list', { name: 'Waiting for an answer' })).toHaveTextContent('Dee')

    await userEvent.click(within(asking).getByRole('button', { name: 'Accept Cy' }))
    expect(await screen.findByRole('button', { name: 'Remove Cy' })).toBeInTheDocument()
    expect(screen.queryByRole('list', { name: 'Asking to be your friend' })).not.toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Cancel request Dee' }))
    expect(await screen.findByText('Cy')).toBeInTheDocument()
    expect(screen.queryByText('Dee')).not.toBeInTheDocument()
    expect(sent(fetchMock, 'DELETE /v1/friends/u8')).toHaveLength(1)
  })

  it('sends a request by email, and explains a refusal', async () => {
    const fetchMock = mockApi({
      ...member,
      'GET /v1/friends': list([]),
      'POST /v1/friends': ({ body }) =>
        JSON.parse(String(body)).email === 'ben@example.com'
          ? { status: 201, body: friend({ status: 'outgoing' }) }
          : { status: 404, body: { error: { code: 'member_not_found', message: 'no member has that email' } } },
    })
    renderApp('/friends')

    expect(await screen.findByText(/No friends yet/)).toBeInTheDocument()
    await userEvent.type(screen.getByLabelText('Add a friend'), 'nobody@example.com')
    await userEvent.click(screen.getByRole('button', { name: 'Send request' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('No member has that email')

    await userEvent.clear(screen.getByLabelText('Add a friend'))
    await userEvent.type(screen.getByLabelText('Add a friend'), 'ben@example.com')
    await userEvent.click(screen.getByRole('button', { name: 'Send request' }))
    expect(await screen.findByRole('status')).toHaveTextContent('Request sent to Ben.')
    expect(sent(fetchMock, 'POST /v1/friends').at(-1)).toEqual({ email: 'ben@example.com' })
  })

  it('is in the menu for members', async () => {
    mockApi({ ...member, 'GET /v1/friends': list([]) })
    renderApp('/')
    await userEvent.click(await screen.findByRole('link', { name: 'Friends' }))
    expect(await screen.findByRole('heading', { name: 'Friends' })).toBeInTheDocument()
  })
})

const patitas: NearbyAssociation = {
  id: 'a1', name: 'Patitas Unidas', city: 'Ciudad de México', country: 'MX', lat: 19.4, lng: -99.1,
  distance_m: 1200, open_needs: 2,
} // prettier-ignore
const membership = (over: Partial<GoldMembership>): GoldMembership => ({
  id: 'g1', association_id: 'a1', association_name: 'Patitas Unidas', status: 'pending', message: null,
  applied_at: '2026-12-25T10:00:00Z', decided_at: null, ...over,
}) // prettier-ignore

describe('gold membership, as a member', () => {
  it('applies from the associations nearby, with a message', async () => {
    Object.defineProperty(navigator, 'geolocation', {
      configurable: true,
      value: { getCurrentPosition: (ok: PositionCallback) => ok({ coords: { latitude: 19.4, longitude: -99.1 } } as GeolocationPosition) },
    })
    let mine: GoldMembership[] = []
    const fetchMock = mockApi({
      ...member,
      'GET /v1/locations': list([]),
      'GET /v1/associations/nearby': list([patitas]),
      'GET /v1/listings/nearby': list([]),
      'GET /v1/gold-memberships': () => ({ status: 200, body: { data: mine } }),
      'POST /v1/associations/a1/gold-membership': () => {
        mine = [membership({})]
        return { status: 201, body: mine[0] }
      },
    })
    renderApp('/')

    await userEvent.click(await screen.findByRole('button', { name: 'Use my location' }))
    await userEvent.click(await screen.findByRole('button', { name: 'Become a gold member of Patitas Unidas' }))
    await userEvent.type(screen.getByLabelText(/Message to Patitas Unidas/), ' I volunteer on Saturdays ')
    await userEvent.click(screen.getByRole('button', { name: 'Apply' }))

    expect(await screen.findByText('Application waiting')).toBeInTheDocument()
    expect(sent(fetchMock, 'POST /v1/associations/a1/gold-membership')).toEqual([{ message: 'I volunteer on Saturdays' }])
  })

  it('lists memberships on the account page, and leaves one', async () => {
    let mine = [membership({ status: 'active' }), membership({ id: 'g2', association_id: 'a2', association_name: 'Gatos', status: 'declined' })]
    mockApi({
      ...member,
      'GET /v1/locations': list([]),
      'GET /v1/gold-memberships': () => ({ status: 200, body: { data: mine } }),
      'DELETE /v1/associations/a1/gold-membership': () => {
        mine = mine.slice(1)
        return { status: 204 }
      },
    })
    renderApp('/account')

    const memberships = await screen.findByRole('list', { name: 'Gold memberships' })
    expect(memberships).toHaveTextContent('Patitas Unidas Gold member')
    expect(memberships).toHaveTextContent('Gatos Application declined')
    expect(within(memberships).queryByRole('button', { name: /Gatos/ })).not.toBeInTheDocument()

    await userEvent.click(within(memberships).getByRole('button', { name: 'Leave Patitas Unidas' }))
    expect(await screen.findByRole('list', { name: 'Gold memberships' })).not.toHaveTextContent('Patitas Unidas')
  })
})

const lucia = { ...sampleUser, id: 'u2', display_name: 'Lucía', role: 'association' as const }
const verified = {
  id: 'a1', name: 'Patitas Unidas', legal_name: null, tax_id: null, description: null, website: null,
  contact_email: null, contact_phone: null, address_line: null, city: 'CDMX', region: null, postal_code: null,
  country: 'MX', lat: 19.4, lng: -99.1, status: 'verified', review_note: null, reviewed_at: null,
  created_at: '2026-12-01T10:00:00Z', account_email: 'lucia@example.com', account_name: 'Lucía',
} satisfies Association // prettier-ignore
const applicant = (over: Partial<GoldMember>): GoldMember => ({
  id: 'g1', user_id: 'u1', display_name: 'Ana', status: 'pending', message: 'I walk dogs there', donations: 3,
  member_since: '2026-06-01T10:00:00Z', applied_at: '2026-12-25T10:00:00Z', decided_at: null, ...over,
}) // prettier-ignore

describe('gold members, as the association', () => {
  it('approves an application', async () => {
    let members = [applicant({}), applicant({ id: 'g2', user_id: 'u5', display_name: 'Eva', status: 'active', decided_at: '2026-12-20T10:00:00Z', message: null })]
    const fetchMock = mockApi({
      ...meAs(lucia),
      'GET /v1/associations/mine': ok(verified),
      'GET /v1/listings/mine': list([]),
      'GET /v1/associations/mine/gold-members': () => ({ status: 200, body: { data: members } }),
      'POST /v1/associations/mine/gold-members/g1/decision': () => {
        members = members.map((m) => (m.id === 'g1' ? { ...m, status: 'active' as const, decided_at: '2026-12-26T10:00:00Z' } : m))
        return { status: 200, body: members[0] }
      },
    })
    renderApp('/association')

    const applications = await screen.findByRole('list', { name: 'Applications' })
    expect(applications).toHaveTextContent('Ana')
    expect(applications).toHaveTextContent('3 donations to you')
    expect(applications).toHaveTextContent('“I walk dogs there”')
    expect(screen.getByRole('heading', { name: '1 gold member' })).toBeInTheDocument()

    await userEvent.click(within(applications).getByRole('button', { name: 'Approve Ana' }))
    expect(await screen.findByRole('heading', { name: '2 gold members' })).toBeInTheDocument()
    expect(screen.getByText('No applications waiting.')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Remove Ana' })).toBeInTheDocument()
    expect(sent(fetchMock, 'POST /v1/associations/mine/gold-members/g1/decision')).toEqual([{ status: 'active' }])
  })
})
