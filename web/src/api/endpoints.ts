import { api } from './client'
import type {
  AssistantTurn,
  AuthResponse,
  Category,
  Condition,
  GeocodedPlace,
  Item,
  List,
  Match,
  NearbyNeed,
  NearbyRefuge,
  PickupLocation,
  Role,
  Size,
  Species,
  User,
} from './types'

export interface SignupInput {
  email: string
  password: string
  display_name: string
  role: Exclude<Role, 'admin'>
}

export interface LoginInput {
  email: string
  password: string
}

export const authApi = {
  signup: (body: SignupInput) => api<AuthResponse>('/v1/auth/signup', { method: 'POST', body }),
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
  nearbyRefuges: ({ lat, lng, radiusM }: NearbyQuery, signal?: AbortSignal) => {
    const params = new URLSearchParams({ lat: String(lat), lng: String(lng) })
    if (radiusM !== undefined) params.set('radius_m', String(radiusM))
    return api<List<NearbyRefuge>>(`/v1/refuges/nearby?${params}`, { signal }).then((r) => r.data)
  },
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
  nearbyNeeds: ({ lat, lng, category, species, size }: NeedsQuery, signal?: AbortSignal) => {
    const params = new URLSearchParams({ lat: String(lat), lng: String(lng), category, species, limit: '50' })
    if (size) params.set('size', size)
    return api<List<NearbyNeed>>(`/v1/needs/nearby?${params}`, { signal }).then((r) => r.data)
  },
  matches: (signal?: AbortSignal) => api<List<Match>>('/v1/matches?limit=100', { signal }).then((r) => r.data),
  proposeMatch: (body: { item_id: string; need_id: string }) =>
    api<Match>('/v1/matches', { method: 'POST', body }),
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
