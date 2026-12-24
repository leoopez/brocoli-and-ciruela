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

export type Species = 'dog' | 'cat' | 'bird' | 'small_mammal' | 'reptile' | 'fish' | 'other' | 'any'
export type Size = 'xs' | 's' | 'm' | 'l' | 'xl' | 'one_size'
export type Condition = 'new' | 'like_new' | 'good' | 'fair'
export type ItemStatus = 'available' | 'reserved' | 'donated' | 'withdrawn'
export type MatchStatus = 'proposed' | 'accepted' | 'declined' | 'scheduled' | 'completed' | 'cancelled'
export type Urgency = 'low' | 'normal' | 'high'

/** A pickup location. Exact coordinates are only ever shown to their owner. */
export interface PickupLocation {
  id: string
  label: string
  city: string | null
  postal_code: string | null
  lat: number
  lng: number
  is_default: boolean
}

/** A match for a typed address, from GET /v1/geocode. */
export interface GeocodedPlace {
  name: string
  city: string
  postal_code: string
  lat: number
  lng: number
}

export interface Item {
  id: string
  category: string
  title: string
  description: string | null
  species: Species
  size: Size | null
  condition: Condition
  quantity: number
  status: ItemStatus
  pickup_location_id: string | null
  created_at: string
}

export interface NearbyNeed {
  id: string
  title: string
  description: string | null
  category: string
  species: Species
  size: Size | null // null: any size
  urgency: Urgency
  still_needed: number
  refuge_id: string
  refuge_name: string
  refuge_verified: boolean
  distance_m: number
}

export interface Match {
  id: string
  status: MatchStatus
  quantity: number
  item_id: string
  item_title: string
  need_id: string | null
  need_title: string | null
  refuge_id: string
  refuge_name: string
  created_at: string
}

/** An item the assistant found in the owner's message. Null: not stated. */
export interface AssistantItem {
  category: string
  title: string
  species: Species | null
  size: Size | null
  condition: Condition | null
  quantity: number
}

export interface AssistantProposal {
  item: AssistantItem
  description: string
  offer: {
    need_title: string
    refuge_name: string
    refuge_verified: boolean
    distance_m: number
    quantity: number
  } | null // null: no refuge nearby needs it, so it would only be listed
}

export interface AssistantResult {
  title: string
  listed: boolean
  offered_to: string | null
  error: string | null
}

/** What the assistant says next: a question, a plan to approve, or what it did. */
export type AssistantTurn =
  | { thread_id: string; status: 'question'; question: string }
  | { thread_id: string; status: 'approval'; proposals: AssistantProposal[] }
  | {
      thread_id: string
      status: 'done'
      found_items: boolean
      approved: boolean
      skipped: string[]
      results: AssistantResult[]
    }
