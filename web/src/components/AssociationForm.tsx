import { useMutation } from '@tanstack/react-query'
import { useState, type FormEvent, type KeyboardEvent } from 'react'
import { donationsApi, type AssociationInput } from '../api/endpoints'
import type { Association, GeocodedPlace } from '../api/types'
import { FormError } from './FormError'

interface Props {
  /** The association being edited; omit to register a new one. */
  current?: Association
  submitLabel: string
  pending: boolean
  error: unknown
  onSubmit(input: AssociationInput): void
  onCancel?(): void
}

type Place = Pick<GeocodedPlace, 'lat' | 'lng'> & {
  name: string
  city?: string
  postal_code?: string
}

/**
 * An association's details. Its address is public once verified; it is found
 * by typing it, with OpenStreetMap.
 */
export function AssociationForm({ current, submitLabel, pending, error, onSubmit, onCancel }: Props) {
  const [place, setPlace] = useState<Place | null>(
    current
      ? {
          lat: current.lat,
          lng: current.lng,
          name: current.address_line ?? current.city ?? 'Saved address',
        }
      : null,
  )
  const [address, setAddress] = useState('')
  const [missingPlace, setMissingPlace] = useState(false)
  const search = useMutation({
    mutationFn: (q: string) => donationsApi.geocode(q),
  })

  function find() {
    if (address.trim().length >= 3) search.mutate(address.trim())
  }

  function onAddressKey(e: KeyboardEvent<HTMLInputElement>) {
    // Enter searches the address instead of sending the whole form.
    if (e.key === 'Enter') {
      e.preventDefault()
      find()
    }
  }

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (!place) {
      setMissingPlace(true)
      return
    }
    const form = new FormData(e.currentTarget)
    const text = (name: string) => String(form.get(name) ?? '').trim()
    onSubmit({
      name: text('name'),
      legal_name: text('legal_name'),
      tax_id: text('tax_id'),
      description: text('description'),
      website: text('website'),
      contact_email: text('contact_email'),
      contact_phone: text('contact_phone'),
      address_line: place.name,
      city: place.city ?? current?.city ?? '',
      postal_code: place.postal_code ?? current?.postal_code ?? '',
      country: current?.country ?? 'MX',
      lat: place.lat,
      lng: place.lng,
    })
  }

  return (
    <form onSubmit={submit} className="form" aria-label="Association details">
      <label>
        Name
        <input name="name" required maxLength={120} defaultValue={current?.name} placeholder="Refugio Huellitas" />
      </label>
      <div className="form-row">
        <label>
          Legal name <span className="hint">(optional)</span>
          <input
            name="legal_name"
            maxLength={200}
            defaultValue={current?.legal_name ?? ''}
            placeholder="Huellitas A.C."
          />
        </label>
        <label>
          RFC <span className="hint">(optional)</span>
          <input name="tax_id" maxLength={20} defaultValue={current?.tax_id ?? ''} autoCapitalize="characters" />
        </label>
      </div>
      <label>
        About the association <span className="hint">(optional)</span>
        <textarea
          name="description"
          rows={3}
          maxLength={2000}
          defaultValue={current?.description ?? ''}
          placeholder="Which animals you care for and how many."
        />
      </label>
      <div className="form-row">
        <label>
          Website <span className="hint">(optional)</span>
          <input
            name="website"
            type="url"
            maxLength={200}
            defaultValue={current?.website ?? ''}
            placeholder="https://"
          />
        </label>
        <label>
          Contact email <span className="hint">(optional)</span>
          <input name="contact_email" type="email" defaultValue={current?.contact_email ?? ''} />
        </label>
        <label>
          Phone <span className="hint">(optional)</span>
          <input name="contact_phone" type="tel" maxLength={30} defaultValue={current?.contact_phone ?? ''} />
        </label>
      </div>

      <fieldset className="choices">
        <legend>Address</legend>
        <span className="hint">Members see it once you're verified, to find you and drop off donations.</span>
        {place && (
          <p>
            <strong>{place.name}</strong>
          </p>
        )}
        <div className="actions">
          <input
            aria-label={place ? 'Search a different address' : 'Search your address'}
            value={address}
            onChange={(e) => setAddress(e.target.value)}
            onKeyDown={onAddressKey}
            maxLength={200}
            placeholder="Calle Colima 100, Roma Norte, CDMX"
          />
          <button type="button" className="button button-secondary" onClick={find} disabled={search.isPending}>
            {search.isPending ? 'Searching…' : 'Find address'}
          </button>
        </div>
        <FormError error={search.error} />
        {search.data?.length === 0 && <p>We couldn't find that address. Try adding the neighbourhood or city.</p>}
        {search.data?.map((p, i) => (
          <label key={`${i}-${p.lat},${p.lng}`} className="choice">
            <input
              type="radio"
              name="place"
              checked={place?.lat === p.lat && place.lng === p.lng && place.name === p.name}
              onChange={() => {
                setPlace({
                  name: p.name,
                  city: p.city,
                  postal_code: p.postal_code,
                  lat: p.lat,
                  lng: p.lng,
                })
                setMissingPlace(false)
              }}
            />
            {p.name}
          </label>
        ))}
        {missingPlace && (
          <p className="form-error" role="alert">
            Find and pick the association's address.
          </p>
        )}
      </fieldset>

      <FormError error={error} />
      <div className="actions">
        <button type="submit" className="button" disabled={pending}>
          {pending ? 'Sending…' : submitLabel}
        </button>
        {onCancel && (
          <button type="button" className="button button-secondary" onClick={onCancel}>
            Cancel
          </button>
        )}
      </div>
    </form>
  )
}
