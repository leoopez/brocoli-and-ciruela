import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { FormEvent } from 'react'
import { Link, useNavigate } from 'react-router'
import { catalogApi, donationsApi, type ItemInput } from '../api/endpoints'
import type { Condition, PickupLocation, Size, Species } from '../api/types'
import { FormError } from '../components/FormError'
import { locateMe } from '../lib/geolocation'
import { conditionLabels, sizeLabels, speciesLabels } from '../lib/labels'

export function NewItemPage() {
  const locations = useQuery({ queryKey: ['locations'], queryFn: ({ signal }) => donationsApi.locations(signal) })

  return (
    <section className="card narrow wide">
      <h1>List an item</h1>
      {locations.isPending && <p className="muted">Loading…</p>}
      <FormError error={locations.error} />
      {locations.data?.length === 0 && <PickupLocationForm />}
      {locations.data && locations.data.length > 0 && <ItemForm pickup={locations.data[0]} />}
    </section>
  )
}

/** Needed once, before the first item: refuges search by distance to it. */
function PickupLocationForm() {
  const queryClient = useQueryClient()
  const mutation = useMutation({
    mutationFn: async (input: { label: string; city: string }) => {
      const at = await locateMe()
      return donationsApi.createLocation({ label: input.label, city: input.city || undefined, ...at })
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['locations'] }),
  })

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    mutation.mutate({ label: String(form.get('label')).trim(), city: String(form.get('city')).trim() })
  }

  return (
    <form onSubmit={onSubmit} className="form">
      <h2>First, where can items be picked up?</h2>
      <p className="muted">
        We save your current location, to about 100 m, and use it to find refuges near you. Only you can see it.
      </p>
      <label>
        Name
        <input name="label" defaultValue="Home" required maxLength={80} />
      </label>
      <label>
        City <span className="hint">(optional)</span>
        <input name="city" autoComplete="address-level2" maxLength={80} />
      </label>
      <FormError error={mutation.error} />
      <button type="submit" className="button" disabled={mutation.isPending}>
        {mutation.isPending ? 'Saving…' : 'Use my current location'}
      </button>
    </form>
  )
}

function ItemForm({ pickup }: { pickup: PickupLocation }) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const categories = useQuery({ queryKey: ['categories'], queryFn: ({ signal }) => catalogApi.categories(signal) })
  const mutation = useMutation({
    mutationFn: donationsApi.createItem,
    onSuccess: async (item) => {
      await queryClient.invalidateQueries({ queryKey: ['items'] })
      navigate(`/items/${item.id}/offer`)
    },
  })

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    const text = (name: string) => String(form.get(name) ?? '').trim()
    const item: ItemInput = {
      category: text('category'),
      title: text('title'),
      species: text('species') as Species,
      condition: text('condition') as Condition,
      quantity: Number(form.get('quantity')),
    }
    if (text('size')) item.size = text('size') as Size
    if (text('description')) item.description = text('description')
    mutation.mutate(item)
  }

  return (
    <form onSubmit={onSubmit} className="form">
      <label>
        What is it?
        <input name="title" required maxLength={120} placeholder="Medium dog bed" />
      </label>
      <div className="form-row">
        <label>
          Category
          <select name="category" required defaultValue="" disabled={!categories.data}>
            <option value="" disabled>
              {categories.data ? 'Choose…' : 'Loading…'}
            </option>
            {categories.data?.map((c) => (
              <option key={c.slug} value={c.slug}>
                {c.name}
              </option>
            ))}
          </select>
        </label>
        <label>
          For
          <select name="species" defaultValue="any">
            {options(speciesLabels)}
          </select>
        </label>
      </div>
      <div className="form-row">
        <label>
          Condition
          <select name="condition" required defaultValue="">
            <option value="" disabled>
              Choose…
            </option>
            {options(conditionLabels)}
          </select>
        </label>
        <label>
          Size
          <select name="size" defaultValue="">
            <option value="">Not sized</option>
            {options(sizeLabels)}
          </select>
        </label>
        <label>
          How many
          <input name="quantity" type="number" min={1} max={1000} defaultValue={1} required />
        </label>
      </div>
      <div className="field">
        <label>
          Description <span className="hint">(optional)</span>
          <textarea name="description" rows={3} maxLength={2000} aria-describedby="description-hint" />
        </label>
        <span id="description-hint" className="hint">
          Anything a refuge should know. Don't include your address or phone number.
        </span>
      </div>
      <p className="muted">
        Picked up from {pickup.label}
        {pickup.city && `, ${pickup.city}`}.
      </p>
      <FormError error={categories.error ?? mutation.error} />
      <div className="actions">
        <button type="submit" className="button" disabled={mutation.isPending || !categories.data}>
          {mutation.isPending ? 'Listing…' : 'List item'}
        </button>
        <Link to="/items">Cancel</Link>
      </div>
    </form>
  )
}

const options = (labels: Record<string, string>) =>
  Object.entries(labels).map(([value, label]) => (
    <option key={value} value={value}>
      {label}
    </option>
  ))
