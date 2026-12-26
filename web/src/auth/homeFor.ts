import type { Role } from '../api/types'

/** Where each kind of account starts after logging in. */
export function homeFor(role: Role): string {
  switch (role) {
    case 'association':
      return '/association'
    case 'staff':
      return '/staff'
    default:
      return '/account'
  }
}
