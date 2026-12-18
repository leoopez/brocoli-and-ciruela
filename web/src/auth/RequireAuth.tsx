import { Navigate, Outlet, useLocation } from 'react-router'
import { useAuth } from './context'

/** Route guard: sends anonymous visitors to /login, then back here. */
export function RequireAuth() {
  const { user, loading } = useAuth()
  const location = useLocation()

  if (loading) return <p className="muted">Loading…</p>
  if (!user) return <Navigate to="/login" replace state={{ from: location.pathname }} />
  return <Outlet />
}
