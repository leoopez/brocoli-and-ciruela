import type { Condition, ItemStatus, MatchStatus, Size, Species, Urgency } from '../api/types'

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
  proposed: 'waiting for the refuge',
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

/** Offers that still tie up the item. The API allows one at a time. */
export const activeMatchStatuses: MatchStatus[] = ['proposed', 'accepted', 'scheduled']
