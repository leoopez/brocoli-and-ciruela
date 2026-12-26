import { Navigate, Outlet } from 'react-router'
import type { Role } from '../api/types'
import { useAuth } from './context'
import { homeFor } from './homeFor'

/**
 * Route guard inside RequireAuth: other kinds of account go to their own
 * start page. The API checks roles too; this only keeps people off pages
 * that would fail for them.
 */
export function RequireRole({ roles }: { roles: Role[] }) {
  const { user } = useAuth()
  if (user && !roles.includes(user.role)) return <Navigate to={homeFor(user.role)} replace />
  return <Outlet />
}
