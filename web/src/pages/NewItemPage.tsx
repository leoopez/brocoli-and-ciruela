import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router'
import { catalogApi, donationsApi, type ItemInput } from '../api/endpoints'
import type { Condition, PickupLocation, Size, Species } from '../api/types'
import { DefaultAddressForm } from '../components/DefaultAddressForm'
import { FormError } from '../components/FormError'
import { PhotoPicker, type PickedPhoto } from '../components/PhotoPicker'
import { labelOptions as options } from '../components/labelOptions'
import { conditionLabels, sizeLabels, speciesLabels } from '../lib/labels'

export function NewItemPage() {
  const locations = useQuery({ queryKey: ['locations'], queryFn: ({ signal }) => donationsApi.locations(signal) })

  return (
    <section className="card narrow wide">
      <h1>List an item</h1>
      {locations.isPending && <p className="muted">Loading…</p>}
      <FormError error={locations.error} />
      {locations.data?.length === 0 && <DefaultAddressForm heading="First, where can items be picked up?" />}
      {locations.data && locations.data.length > 0 && <ItemForm pickup={locations.data[0]} />}
    </section>
  )
}

function ItemForm({ pickup }: { pickup: PickupLocation }) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const categories = useQuery({ queryKey: ['categories'], queryFn: ({ signal }) => catalogApi.categories(signal) })
  const [photos, setPhotos] = useState<PickedPhoto[]>([])
  const mutation = useMutation({
    mutationFn: async (input: ItemInput) => {
      const item = await donationsApi.createItem(input)
      // One at a time, so they keep the order they were picked in.
      let failed = 0
      for (const photo of photos) {
        await donationsApi.addItemPhoto(item.id, photo.blob).catch(() => failed++)
      }
      return { item, failed }
    },
    onSuccess: async ({ item, failed }) => {
      await queryClient.invalidateQueries({ queryKey: ['items'] })
      if (failed === 0) navigate(`/items/${item.id}/offer`)
      // The item is listed either way: say so, rather than invite a duplicate.
      else navigate('/items', { state: { photosFailed: { title: item.title, count: failed } } })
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
          Anything an association should know. Don't include your address or phone number.
        </span>
      </div>
      <PhotoPicker photos={photos} onChange={setPhotos} />
      <p className="muted">
        Picked up from {pickup.label}
        {pickup.city && `, ${pickup.city}`}.
      </p>
      <FormError error={categories.error ?? mutation.error} />
      <div className="actions">
        <button type="submit" className="button" disabled={mutation.isPending || !categories.data}>
          {mutation.isPending ? (photos.length > 0 ? 'Listing and uploading photos…' : 'Listing…') : 'List item'}
        </button>
        <Link to="/items">Cancel</Link>
      </div>
    </form>
  )
}
