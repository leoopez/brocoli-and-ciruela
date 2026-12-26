import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { donationsApi } from '../api/endpoints'
import { useAuth } from '../auth/context'
import { DefaultAddressForm } from '../components/DefaultAddressForm'
import { FormError } from '../components/FormError'
import { MyGoldMemberships } from '../components/GoldMembership'
import { roleLabels } from '../lib/labels'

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
      {user.role === 'member' && (
        <>
          <DefaultAddress />
          <MyGoldMemberships />
          <p>
            <Link to="/friends">Your friends</Link>
          </p>
        </>
      )}
      {user.role === 'association' && (
        <p>
          <Link to="/association">Your association and its review status</Link>
        </p>
      )}
      {user.role === 'staff' && (
        <p>
          <Link to="/staff">Associations waiting for review</Link>
        </p>
      )}
      <button type="button" className="button button-secondary" onClick={onLogout}>
        Log out
      </button>
    </section>
  )
}

/** Where items are picked up from, and associations searched from when location access is off. */
function DefaultAddress() {
  const locations = useQuery({ queryKey: ['locations'], queryFn: ({ signal }) => donationsApi.locations(signal) })
  const [changing, setChanging] = useState(false)
  const current = locations.data?.find((l) => l.is_default) ?? locations.data?.[0]

  if (locations.isPending) return <p className="muted">Loading your address…</p>
  if (locations.error) return <FormError error={locations.error} />
  if (!current || changing) {
    return (
      <DefaultAddressForm
        heading={current ? 'Change your default address' : 'Add a default address'}
        onSaved={() => setChanging(false)}
      />
    )
  }
  return (
    <dl className="details">
      <dt>Default address</dt>
      <dd>
        {current.label}
        {current.city && `, ${current.city}`}{' '}
        <button type="button" className="button button-secondary button-small" onClick={() => setChanging(true)}>
          Change
        </button>
      </dd>
    </dl>
  )
}
