import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { donationsApi, type LocationInput } from '../api/endpoints'
import type { GeocodedPlace } from '../api/types'
import { locateMe } from '../lib/geolocation'
import { FormError } from './FormError'

/**
 * Saves the owner's default pickup address: from the browser's location, or,
 * when location access is blocked or unwanted, from an address they type.
 * Either way only coordinates to about 100 m are kept.
 */
export function DefaultAddressForm({ heading, onSaved }: { heading: string; onSaved?: () => void }) {
  const queryClient = useQueryClient()
  const [label, setLabel] = useState('Home')
  const [city, setCity] = useState('')
  const [picked, setPicked] = useState<GeocodedPlace | null>(null)

  const save = useMutation({
    mutationFn: (input: Omit<LocationInput, 'label' | 'is_default'>) =>
      donationsApi.createLocation({ ...input, label: label.trim() || 'Home', is_default: true }),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['locations'] })
      onSaved?.()
    },
  })
  const locate = useMutation({
    mutationFn: locateMe,
    onSuccess: (at) => save.mutate({ ...at, city: city.trim() || undefined }),
  })
  const search = useMutation({
    mutationFn: (address: string) => donationsApi.geocode(address),
    onMutate: () => setPicked(null),
    onSuccess: (places) => setPicked(places[0] ?? null),
  })

  function onSearch(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    search.mutate(String(new FormData(e.currentTarget).get('address')).trim())
  }

  function savePicked() {
    if (!picked) return
    const { postal_code, lat, lng } = picked
    save.mutate({ lat, lng, city: picked.city || city.trim() || undefined, postal_code: postal_code || undefined })
  }

  const busy = locate.isPending || save.isPending

  return (
    <div className="form">
      <h2>{heading}</h2>
      <p className="muted">
        Associations are found by distance to it. We keep it to about 100 m, and only you can see it.
      </p>
      <label>
        Name
        <input value={label} onChange={(e) => setLabel(e.target.value)} required maxLength={80} />
      </label>
      <label>
        City <span className="hint">(optional)</span>
        <input value={city} onChange={(e) => setCity(e.target.value)} autoComplete="address-level2" maxLength={80} />
      </label>

      <div className="actions">
        <button type="button" className="button" onClick={() => locate.mutate()} disabled={busy}>
          {locate.isPending ? 'Finding you…' : 'Use my current location'}
        </button>
      </div>
      {locate.error && (
        <p className="form-error" role="alert">
          {locate.error.message} You can type your address below instead.
        </p>
      )}

      <form onSubmit={onSearch} className="form" aria-label="Find your address">
        <label>
          Or type your address
          <input
            name="address"
            autoComplete="street-address"
            required
            minLength={3}
            maxLength={200}
            placeholder="Calle de Serrano 1, Madrid"
          />
        </label>
        <span className="hint">Looked up with OpenStreetMap.</span>
        <div className="actions">
          <button type="submit" className="button button-secondary" disabled={search.isPending}>
            {search.isPending ? 'Searching…' : 'Find address'}
          </button>
        </div>
      </form>
      <FormError error={search.error} />
      {search.data?.length === 0 && <p>We couldn't find that address. Try adding the city or postal code.</p>}
      {search.data && search.data.length > 0 && (
        <>
          <fieldset className="choices">
            <legend>Which one is it?</legend>
            {search.data.map((place, i) => (
              <label key={`${i}-${place.lat},${place.lng}`} className="choice">
                <input
                  type="radio"
                  name="place"
                  checked={picked === place}
                  onChange={() => setPicked(place)}
                />
                {place.name}
              </label>
            ))}
          </fieldset>
          <div className="actions">
            <button type="button" className="button" onClick={savePicked} disabled={!picked || busy}>
              {save.isPending ? 'Saving…' : 'Save this address'}
            </button>
          </div>
        </>
      )}
      <FormError error={save.error} />
    </div>
  )
}
