import { api, ApiError } from './client'
import type {
  Association,
  AssociationStatus,
  AssistantTurn,
  AuthResponse,
  Category,
  Condition,
  Friend,
  GeocodedPlace,
  GoldMember,
  GoldMembership,
  GoldStatus,
  Item,
  List,
  Listing,
  ListingStatus,
  Match,
  NearbyAssociation,
  NearbyListing,
  NearbyMember,
  NearbyNeed,
  Photo,
  PickupLocation,
  Size,
  Species,
  User,
} from './types'

export interface SignupInput {
  email: string
  password: string
  display_name: string
}

export interface LoginInput {
  email: string
  password: string
}

export const authApi = {
  /** A member: everyone who donates. */
  signup: (body: SignupInput) => api<AuthResponse>('/v1/auth/signup', { method: 'POST', body }),
  /** The login for an association, whose details are sent next with associationsApi.create. */
  signupAssociation: (body: SignupInput) =>
    api<AuthResponse>('/v1/auth/signup/association', { method: 'POST', body }),
  login: (body: LoginInput) => api<AuthResponse>('/v1/auth/login', { method: 'POST', body }),
  logout: () => api<void>('/v1/auth/logout', { method: 'POST' }),
  me: (signal?: AbortSignal) => api<{ user: User }>('/v1/me', { signal }).then((r) => r.user),
}

export interface NearbyQuery {
  lat: number
  lng: number
  radiusM?: number
}

export const catalogApi = {
  categories: (signal?: AbortSignal) => api<List<Category>>('/v1/categories', { signal }).then((r) => r.data),
  nearbyAssociations: ({ lat, lng, radiusM }: NearbyQuery, signal?: AbortSignal) => {
    const params = new URLSearchParams({ lat: String(lat), lng: String(lng), limit: '50' })
    if (radiusM !== undefined) params.set('radius_m', String(radiusM))
    return api<List<NearbyAssociation>>(`/v1/associations/nearby?${params}`, { signal }).then((r) => r.data)
  },
}

export interface AssociationInput {
  name: string
  legal_name?: string
  tax_id?: string
  description?: string
  website?: string
  contact_email?: string
  contact_phone?: string
  address_line?: string
  city?: string
  region?: string
  postal_code?: string
  country?: string
  lat: number
  lng: number
}

/** The association account's own association. */
export const associationsApi = {
  /** Null when the account hasn't registered its association yet. */
  mine: (signal?: AbortSignal) =>
    api<Association>('/v1/associations/mine', { signal }).catch((err: unknown) => {
      if (err instanceof ApiError && err.code === 'no_association') return null
      throw err
    }),
  create: (body: AssociationInput) => api<Association>('/v1/associations', { method: 'POST', body }),
  update: (body: AssociationInput) => api<Association>('/v1/associations/mine', { method: 'PUT', body }),
}

export interface ListingInput {
  category: string
  title: string
  description?: string
  species: Species
  size?: Size
  condition: Condition
  quantity: number
  price_cents: number
  status?: ListingStatus
}

/** Associations' shops: anyone browses nearby stock; a verified association manages its own. */
export const shopApi = {
  nearby: ({ lat, lng, radiusM }: NearbyQuery, signal?: AbortSignal) => {
    const params = new URLSearchParams({ lat: String(lat), lng: String(lng), limit: '50' })
    if (radiusM !== undefined) params.set('radius_m', String(radiusM))
    return api<List<NearbyListing>>(`/v1/listings/nearby?${params}`, { signal }).then((r) => r.data)
  },
  mine: (signal?: AbortSignal) => api<List<Listing>>('/v1/listings/mine?limit=100', { signal }).then((r) => r.data),
  create: (body: ListingInput) => api<Listing>('/v1/listings', { method: 'POST', body }),
  update: (id: string, body: ListingInput) =>
    api<Listing>(`/v1/listings/${encodeURIComponent(id)}`, { method: 'PUT', body }),
}

export type ReviewDecision = Exclude<AssociationStatus, 'pending'>

/** Platform staff verifying associations. */
export const staffApi = {
  associations: (status: AssociationStatus | '', signal?: AbortSignal) => {
    const params = new URLSearchParams({ limit: '100' })
    if (status) params.set('status', status)
    return api<List<Association>>(`/v1/staff/associations?${params}`, { signal }).then((r) => r.data)
  },
  review: (id: string, body: { status: ReviewDecision; note?: string }) =>
    api<Association>(`/v1/staff/associations/${encodeURIComponent(id)}/review`, { method: 'POST', body }),
}

export interface LocationInput {
  label: string
  city?: string
  postal_code?: string
  lat: number
  lng: number
  is_default?: boolean
}

export interface ItemInput {
  category: string
  title: string
  description?: string
  species: Species
  size?: Size
  condition: Condition
  quantity: number
}

export interface NeedsQuery {
  lat: number
  lng: number
  category: string
  species: Species
  size: Size | null
}

/** The owner's own pickup locations, items and offers. All need a session. */
export const donationsApi = {
  locations: (signal?: AbortSignal) => api<List<PickupLocation>>('/v1/locations', { signal }).then((r) => r.data),
  createLocation: (body: LocationInput) => api<PickupLocation>('/v1/locations', { method: 'POST', body }),
  /** Places matching a typed address, for owners who don't share their location. Saves nothing. */
  geocode: (address: string, signal?: AbortSignal) =>
    api<List<GeocodedPlace>>(`/v1/geocode?${new URLSearchParams({ q: address })}`, { signal }).then((r) => r.data),
  items: (signal?: AbortSignal) => api<List<Item>>('/v1/items?limit=100', { signal }).then((r) => r.data),
  createItem: (body: ItemInput) => api<Item>('/v1/items', { method: 'POST', body }),
  /** Adds a JPEG or PNG photo to one of the owner's items, after its others. */
  addItemPhoto: (itemId: string, photo: Blob) => {
    const body = new FormData()
    body.append('photo', photo, 'photo.jpg')
    return api<Photo>(`/v1/items/${encodeURIComponent(itemId)}/photos`, { method: 'POST', body })
  },
  nearbyNeeds: ({ lat, lng, category, species, size }: NeedsQuery, signal?: AbortSignal) => {
    const params = new URLSearchParams({ lat: String(lat), lng: String(lng), category, species, limit: '50' })
    if (size) params.set('size', size)
    return api<List<NearbyNeed>>(`/v1/needs/nearby?${params}`, { signal }).then((r) => r.data)
  },
  matches: (signal?: AbortSignal) => api<List<Match>>('/v1/matches?limit=100', { signal }).then((r) => r.data),
  proposeMatch: (body: { item_id: string; need_id: string }) =>
    api<Match>('/v1/matches', { method: 'POST', body }),
}

/** A member's friends: other members, known by name. */
export const friendsApi = {
  list: (signal?: AbortSignal) => api<List<Friend>>('/v1/friends', { signal }).then((r) => r.data),
  /** Asks the member with this email; if they already asked you, you become friends. */
  add: (email: string) => api<Friend>('/v1/friends', { method: 'POST', body: { email } }),
  /** The same, for a member found in the people-nearby search. */
  addById: (userId: string) => api<Friend>('/v1/friends', { method: 'POST', body: { user_id: userId } }),
  accept: (userId: string) => api<Friend>(`/v1/friends/${encodeURIComponent(userId)}/accept`, { method: 'POST' }),
  /** Unfriends, declines their request, or withdraws yours. */
  remove: (userId: string) => api<void>(`/v1/friends/${encodeURIComponent(userId)}`, { method: 'DELETE' }),
}

export interface PeopleQuery extends NearbyQuery {
  /** Part of their name; empty for anyone. */
  name?: string
}

/** Members who chose to be found, near a point. */
export const peopleApi = {
  nearby: ({ lat, lng, radiusM, name }: PeopleQuery, signal?: AbortSignal) => {
    const params = new URLSearchParams({ lat: String(lat), lng: String(lng), limit: '50' })
    if (radiusM !== undefined) params.set('radius_m', String(radiusM))
    if (name) params.set('q', name)
    return api<List<NearbyMember>>(`/v1/people/nearby?${params}`, { signal }).then((r) => r.data)
  },
  /** Shows or hides the member in other members' search. Returns the updated user. */
  setDiscoverable: (discoverable: boolean) =>
    api<{ user: User }>('/v1/me/discoverable', { method: 'PUT', body: { discoverable } }).then((r) => r.user),
}

const goldPath = (associationId: string) => `/v1/associations/${encodeURIComponent(associationId)}/gold-membership`

/** Gold members follow and back an association, which approves them. */
export const goldApi = {
  /** The member's own memberships and applications. */
  mine: (signal?: AbortSignal) => api<List<GoldMembership>>('/v1/gold-memberships', { signal }).then((r) => r.data),
  apply: (associationId: string, message: string) =>
    api<GoldMembership>(goldPath(associationId), { method: 'POST', body: message ? { message } : {} }),
  /** Withdraws an application, or stops being a gold member. */
  leave: (associationId: string) => api<void>(goldPath(associationId), { method: 'DELETE' }),
  /** The association's applicants and gold members, pending first. */
  members: (signal?: AbortSignal) =>
    api<List<GoldMember>>('/v1/associations/mine/gold-members?limit=100', { signal }).then((r) => r.data),
  decide: (id: string, status: Exclude<GoldStatus, 'pending'>) =>
    api<GoldMember>(`/v1/associations/mine/gold-members/${encodeURIComponent(id)}/decision`, {
      method: 'POST',
      body: { status },
    }),
}

/** The donation assistant. It acts as the logged-in owner and asks before changing anything. */
export const assistantApi = {
  start: (message: string) => api<AssistantTurn>('/agent/threads', { method: 'POST', body: { message } }),
  reply: (threadId: string, reply: string | boolean) =>
    api<AssistantTurn>(`/agent/threads/${encodeURIComponent(threadId)}/reply`, {
      method: 'POST',
      body: { reply },
    }),
}
