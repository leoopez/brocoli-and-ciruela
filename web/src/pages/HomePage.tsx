import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link } from 'react-router'
import { catalogApi } from '../api/endpoints'
import { useAuth } from '../auth/context'
import { FormError } from '../components/FormError'
import { formatDistance } from '../lib/format'

export function HomePage() {
  const { user } = useAuth()

  return (
    <>
      <section className="hero">
        <h1>Give your pet's old gear a second life</h1>
        <p className="lead">
          Collars, beds, carriers and toys your pets have outgrown can help animals at a refuge near you. List what
          you have, see what refuges need, and hand it over locally.
        </p>
        {!user && (
          <p>
            <Link to="/signup" className="button">
              Get started
            </Link>
          </p>
        )}
      </section>
      <NearbyRefuges />
    </>
  )
}

type Position = { lat: number; lng: number }
type Locate = { state: 'idle' } | { state: 'locating' } | { state: 'error'; message: string } | { state: 'ready'; at: Position }

function NearbyRefuges() {
  const [locate, setLocate] = useState<Locate>({ state: 'idle' })
  const at = locate.state === 'ready' ? locate.at : null

  const refuges = useQuery({
    queryKey: ['refuges', 'nearby', at],
    queryFn: ({ signal }) => catalogApi.nearbyRefuges(at!, signal),
    enabled: at !== null,
  })

  function findMe() {
    if (!('geolocation' in navigator)) {
      setLocate({ state: 'error', message: 'Your browser cannot share its location.' })
      return
    }
    setLocate({ state: 'locating' })
    navigator.geolocation.getCurrentPosition(
      // About 100 m of precision is plenty for a 15 km search.
      (pos) => setLocate({ state: 'ready', at: { lat: round(pos.coords.latitude), lng: round(pos.coords.longitude) } }),
      () => setLocate({ state: 'error', message: 'Could not get your location. Check that location access is allowed.' }),
      { timeout: 10_000, maximumAge: 300_000 },
    )
  }

  return (
    <section className="card" aria-labelledby="nearby-title">
      <h2 id="nearby-title">Refuges near you</h2>
      {locate.state !== 'ready' && (
        <>
          <p className="muted">We use your location once, to find refuges within 15 km. It is not saved.</p>
          <button type="button" className="button" onClick={findMe} disabled={locate.state === 'locating'}>
            {locate.state === 'locating' ? 'Finding you…' : 'Use my location'}
          </button>
          {locate.state === 'error' && (
            <p className="form-error" role="alert">
              {locate.message}
            </p>
          )}
        </>
      )}

      {at && refuges.isPending && <p className="muted">Searching…</p>}
      <FormError error={refuges.error} />
      {refuges.data?.length === 0 && <p>No refuges within 15 km yet.</p>}
      {refuges.data && refuges.data.length > 0 && (
        <ul className="refuge-list">
          {refuges.data.map((r) => (
            <li key={r.id}>
              <div>
                <strong>{r.name}</strong>
                {r.verified && <span className="badge">Verified</span>}
                <div className="muted">{[r.city, r.country].filter(Boolean).join(', ')}</div>
              </div>
              <div className="refuge-meta">
                <span>{formatDistance(r.distance_m)}</span>
                <span className="muted">
                  {r.open_needs === 1 ? '1 open request' : `${r.open_needs} open requests`}
                </span>
              </div>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

const round = (n: number) => Math.round(n * 1000) / 1000
