// Shapes returned by the Go API. Keep in step with docs/api.md.

/** member: donates and buys. association: an association's account. staff: verifies associations. */
export type Role = 'member' | 'association' | 'staff'

export interface User {
  id: string
  email: string
  display_name: string
  role: Role
  email_verified: boolean
  /** A member who shows up in other members' people-nearby search. */
  discoverable: boolean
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

/** A verified association, from GET /v1/associations/nearby. Only verified ones are listed. */
export interface NearbyAssociation {
  id: string
  name: string
  city: string | null
  country: string
  lat: number
  lng: number
  distance_m: number
  open_needs: number
}

export type AssociationStatus = 'pending' | 'verified' | 'rejected' | 'suspended'

/** An association's full profile, as its own account and staff see it. */
export interface Association {
  id: string
  name: string
  legal_name: string | null
  tax_id: string | null
  description: string | null
  website: string | null
  contact_email: string | null
  contact_phone: string | null
  address_line: string | null
  city: string | null
  region: string | null
  postal_code: string | null
  country: string
  lat: number
  lng: number
  status: AssociationStatus
  /** Why staff rejected or suspended it. */
  review_note: string | null
  reviewed_at: string | null
  created_at: string
  account_email: string
  account_name: string
}

export type ListingStatus = 'active' | 'withdrawn'

/** An item in an association's shop, as the association sees it. At quantity 0 it is sold out. */
export interface Listing {
  id: string
  category: string
  title: string
  description: string | null
  species: Species
  size: Size | null
  condition: Condition
  quantity: number
  /** Symbolic price in centavos; 0 is free. */
  price_cents: number
  currency: string
  status: ListingStatus
  created_at: string
  updated_at: string
}

/** An in-stock shop item from a verified association near the search point. */
export interface NearbyListing {
  id: string
  category: string
  title: string
  description: string | null
  species: Species
  size: Size | null
  condition: Condition
  quantity: number
  price_cents: number
  currency: string
  association_id: string
  association_name: string
  distance_m: number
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
  /** In the order they were added; the first is the item's main photo. */
  photos: Photo[]
}

/** An item photo. `url` is a path on the API, such as /v1/photos/…jpg. */
export interface Photo {
  id: string
  url: string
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
  association_id: string
  association_name: string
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
  association_id: string
  association_name: string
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
    association_name: string
    distance_m: number
    quantity: number
  } | null // null: no association nearby needs it, so it would only be listed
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

/** How a member stands with another: friends, or a request one way or the other. */
export type FriendStatus = 'friends' | 'incoming' | 'outgoing'

/** Another member, as one member sees them: by name only, never by email. */
export interface Friend {
  user_id: string
  display_name: string
  status: FriendStatus
  /** When they became friends, or when the request was sent. */
  since: string
}

/**
 * A discoverable member near a search point. Their address stays private:
 * only their city and a distance rounded up to the whole kilometre.
 */
export interface NearbyMember {
  user_id: string
  display_name: string
  city: string | null
  distance_km: number
  mutual_friends: number
  /** Where you stand with them; null when neither of you has asked. */
  status: FriendStatus | null
}

export type GoldStatus = 'pending' | 'active' | 'declined'

/** A member's gold membership of an association: they follow and back it. */
export interface GoldMembership {
  id: string
  association_id: string
  association_name: string
  status: GoldStatus
  message: string | null
  applied_at: string
  decided_at: string | null
}

/** A member who applied to be a gold member, as the association sees them. */
export interface GoldMember {
  id: string
  user_id: string
  display_name: string
  status: GoldStatus
  message: string | null
  /** Donations they have handed over to this association. */
  donations: number
  member_since: string
  applied_at: string
  decided_at: string | null
}
