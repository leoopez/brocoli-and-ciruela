import { useNavigate } from 'react-router'
import type { Role } from '../api/types'
import { useAuth } from '../auth/context'

const roleLabels: Record<Role, string> = {
  owner: 'Pet owner',
  refuge_staff: 'Refuge staff',
  admin: 'Administrator',
}

export function AccountPage() {
  const { user, logout } = useAuth()
  const navigate = useNavigate()
  if (!user) return null // RequireAuth guarantees a user; this satisfies the types.

  async function onLogout() {
    await logout()
    navigate('/', { replace: true })
  }

  return (
    <section className="card narrow">
      <h1>Hi, {user.display_name}</h1>
      <dl className="details">
        <dt>Email</dt>
        <dd>
          {user.email}
          {!user.email_verified && <span className="badge badge-warn">Not verified</span>}
        </dd>
        <dt>Account type</dt>
        <dd>{roleLabels[user.role]}</dd>
        <dt>Member since</dt>
        <dd>{new Date(user.created_at).toLocaleDateString(undefined, { dateStyle: 'long' })}</dd>
      </dl>
      <button type="button" className="button button-secondary" onClick={onLogout}>
        Log out
      </button>
    </section>
  )
}
