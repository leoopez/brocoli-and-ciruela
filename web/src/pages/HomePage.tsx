import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link } from 'react-router'
import { catalogApi, donationsApi, shopApi } from '../api/endpoints'
import type { PickupLocation } from '../api/types'
import { useAuth } from '../auth/context'
import { FormError } from '../components/FormError'
import { GoldApply } from '../components/GoldMembership'
import { formatDistance, formatPrice } from '../lib/format'
import { conditionLabels, sizeLabels } from '../lib/labels'
import { locateMe, type Position } from '../lib/geolocation'

export function HomePage() {
  const { user } = useAuth()

  return (
    <>
      <section className="hero">
        <h1>Give your pet's old gear a second life</h1>
        <p className="lead">
          Collars, beds, carriers and toys your pets have outgrown can help animals at an association near you. List
          what you have, see what associations need, and hand it over locally.
        </p>
        {!user && (
          <p className="actions">
            <Link to="/signup" className="button">
              Get started
            </Link>
            <Link to="/associations/signup">Register an association</Link>
          </p>
        )}
      </section>
      <NearbyAssociations />
    </>
  )
}

type Locate =
  | { state: 'idle' }
  | { state: 'locating' }
  | { state: 'error'; message: string }
  | { state: 'ready'; at: Position; saved?: PickupLocation }

function NearbyAssociations() {
  const { user } = useAuth()
  const [locate, setLocate] = useState<Locate>({ state: 'idle' })
  const at = locate.state === 'ready' ? locate.at : null

  // A logged-in member's default address, for when the browser's location is off.
  const locations = useQuery({
    queryKey: ['locations'],
    queryFn: ({ signal }) => donationsApi.locations(signal),
    enabled: user?.role === 'member',
  })
  const saved = locations.data?.find((l) => l.is_default) ?? locations.data?.[0]
  const searchFrom = (address: PickupLocation) =>
    setLocate({ state: 'ready', at: { lat: address.lat, lng: address.lng }, saved: address })

  const associations = useQuery({
    queryKey: ['associations', 'nearby', at],
    queryFn: ({ signal }) => catalogApi.nearbyAssociations(at!, signal),
    enabled: at !== null,
  })

  function findMe() {
    setLocate({ state: 'locating' })
    // About 100 m of precision is plenty for a 15 km search.
    locateMe().then(
      (at) => setLocate({ state: 'ready', at }),
      (err: Error) => (saved ? searchFrom(saved) : setLocate({ state: 'error', message: err.message })),
    )
  }

  return (
    <section className="card" aria-labelledby="nearby-title">
      <h2 id="nearby-title">Associations near you</h2>
      {locate.state !== 'ready' && (
        <>
          <p className="muted">We use your location once, to find associations within 15 km. It is not saved.</p>
          <div className="actions">
            <button type="button" className="button" onClick={findMe} disabled={locate.state === 'locating'}>
              {locate.state === 'locating' ? 'Finding you…' : 'Use my location'}
            </button>
            {saved && (
              <button type="button" className="button button-secondary" onClick={() => searchFrom(saved)}>
                Use my address ({saved.label})
              </button>
            )}
          </div>
          {locate.state === 'error' && (
            <p className="form-error" role="alert">
              {locate.message}
              {user?.role === 'member' && (
                <>
                  {' '}
                  Or <Link to="/account">add a default address</Link> to search from.
                </>
              )}
            </p>
          )}
        </>
      )}
      {locate.state === 'ready' && locate.saved && (
        <p className="muted">
          Near your address “{locate.saved.label}”{locate.saved.city && `, ${locate.saved.city}`}.
        </p>
      )}

      {at && associations.isPending && <p className="muted">Searching…</p>}
      <FormError error={associations.error} />
      {associations.data?.length === 0 && <p>No associations within 15 km yet.</p>}
      {associations.data && associations.data.length > 0 && (
        <ul className="place-list">
          {associations.data.map((r) => (
            <li key={r.id}>
              <div>
                <strong>{r.name}</strong>
                <div className="muted">{[r.city, r.country].filter(Boolean).join(', ')}</div>
              </div>
              <div className="place-meta">
                <span>{formatDistance(r.distance_m)}</span>
                <span className="muted">
                  {r.open_needs === 1 ? '1 open request' : `${r.open_needs} open requests`}
                </span>
                {user?.role === 'member' && <GoldApply associationId={r.id} associationName={r.name} />}
              </div>
            </li>
          ))}
        </ul>
      )}
      {at && <NearbyShop at={at} />}
    </section>
  )
}

/** What associations near the point offer at symbolic prices. */
function NearbyShop({ at }: { at: Position }) {
  const listings = useQuery({
    queryKey: ['listings', 'nearby', at],
    queryFn: ({ signal }) => shopApi.nearby(at, signal),
  })

  return (
    <>
      <h2 id="shop-title" className="section-title">
        From associations' shops
      </h2>
      <p className="muted">
        Associations offer donated gear at a very low price. What you pay goes to the association.
      </p>
      {listings.isPending && <p className="muted">Searching…</p>}
      <FormError error={listings.error} />
      {listings.data?.length === 0 && <p>Nothing in shops within 15 km yet.</p>}
      {listings.data && listings.data.length > 0 && (
        <ul className="item-list" aria-labelledby="shop-title">
          {listings.data.map((l) => (
            <li key={l.id}>
              <div>
                <strong>{l.title}</strong>
                <div className="muted">
                  {conditionLabels[l.condition]}
                  {l.size && ` · ${sizeLabels[l.size]}`} · {l.association_name}, {formatDistance(l.distance_m)}
                </div>
                {l.description && <p className="need-description">{l.description}</p>}
              </div>
              <div className="place-meta">
                <strong>{formatPrice(l.price_cents, l.currency)}</strong>
                {/* TODO(payments): checkout once a provider is chosen; see docs/payments.md. */}
                <button
                  type="button"
                  className="button button-small"
                  disabled
                  title="Paying in the app is coming soon"
                  aria-label={`Buy ${l.title}, coming soon`}
                >
                  Buy
                </button>
                <span className="hint">Coming soon</span>
              </div>
            </li>
          ))}
        </ul>
      )}
    </>
  )
}
