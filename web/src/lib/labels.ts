import type {
  AssociationStatus,
  Condition,
  GoldStatus,
  ItemStatus,
  MatchStatus,
  Role,
  Size,
  Species,
  Urgency,
} from '../api/types'

// Words for the API's enum values. Order is the order shown in forms.

export const speciesLabels: Record<Species, string> = {
  any: 'Any animal',
  dog: 'Dog',
  cat: 'Cat',
  bird: 'Bird',
  small_mammal: 'Small mammal',
  reptile: 'Reptile',
  fish: 'Fish',
  other: 'Other',
}

export const sizeLabels: Record<Size, string> = {
  xs: 'Extra small',
  s: 'Small',
  m: 'Medium',
  l: 'Large',
  xl: 'Extra large',
  one_size: 'One size',
}

export const conditionLabels: Record<Condition, string> = {
  new: 'New',
  like_new: 'Like new',
  good: 'Good',
  fair: 'Fair',
}

export const itemStatusLabels: Record<ItemStatus, string> = {
  available: 'Available',
  reserved: 'Reserved',
  donated: 'Donated',
  withdrawn: 'Withdrawn',
}

export const matchStatusLabels: Record<MatchStatus, string> = {
  proposed: 'waiting for the association',
  accepted: 'accepted',
  declined: 'declined',
  scheduled: 'handoff scheduled',
  completed: 'completed',
  cancelled: 'cancelled',
}

export const urgencyLabels: Record<Urgency, string> = {
  low: 'Low urgency',
  normal: 'Normal urgency',
  high: 'Urgent',
}

export const roleLabels: Record<Role, string> = {
  member: 'Member',
  association: 'Association',
  staff: 'Platform staff',
}

export const associationStatusLabels: Record<AssociationStatus, string> = {
  pending: 'Waiting for review',
  verified: 'Verified',
  rejected: 'Changes requested',
  suspended: 'Suspended',
}

/** A gold membership, from the member's side. */
export const goldStatusLabels: Record<GoldStatus, string> = {
  pending: 'Application waiting',
  active: 'Gold member',
  declined: 'Application declined',
}

/** Offers that still tie up the item. The API allows one at a time. */
export const activeMatchStatuses: MatchStatus[] = ['proposed', 'accepted', 'scheduled']
