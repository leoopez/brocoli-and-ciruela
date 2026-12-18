import { api } from './client'
import type { AuthResponse, Category, List, NearbyRefuge, Role, User } from './types'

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
