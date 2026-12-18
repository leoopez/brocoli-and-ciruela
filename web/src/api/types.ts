// Shapes returned by the Go API. Keep in step with docs/api.md.

export type Role = 'owner' | 'refuge_staff' | 'admin'

export interface User {
  id: string
  email: string
  display_name: string
  role: Role
  email_verified: boolean
  created_at: string
}

export interface AuthResponse {
  user: User
  token: string
  expires_at: string
}

export interface Category {
  id: string
  slug: string
  name: string
  parent_id: string | null
}

export interface NearbyRefuge {
  id: string
  name: string
  city: string | null
  country: string
  lat: number
  lng: number
  distance_m: number
  verified: boolean
  open_needs: number
}

export interface List<T> {
  data: T[]
}
