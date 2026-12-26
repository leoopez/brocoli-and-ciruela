import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { catalogApi, shopApi, type ListingInput } from '../api/endpoints'
import type { Condition, Listing, ListingStatus, Size, Species } from '../api/types'
import { formatPrice } from '../lib/format'
import { conditionLabels, sizeLabels, speciesLabels } from '../lib/labels'
import { FormError } from './FormError'
import { labelOptions } from './labelOptions'

const mineKey = ['listings', 'mine'] as const

/** A verified association's shop: items it offers members at a symbolic price. */
export function ShopManager() {
  const listings = useQuery({ queryKey: mineKey, queryFn: ({ signal }) => shopApi.mine(signal) })
  const [adding, setAdding] = useState(false)
  const [editing, setEditing] = useState<string | null>(null)

  return (
    <section className="card wide" aria-labelledby="shop-title">
      <div className="card-header">
        <h2 id="shop-title">Your shop</h2>
        {!adding && (
          <button type="button" className="button button-small" onClick={() => setAdding(true)}>
            Add an item
          </button>
        )}
      </div>
      <p className="muted">
        Offer donated items to members nearby at a very low price, as a donation to your association. Paying in the app
        is coming soon.
      </p>
      {adding && <ListingForm onDone={() => setAdding(false)} />}
      {listings.isPending && <p className="muted">Loading…</p>}
      <FormError error={listings.error} />
      {listings.data?.length === 0 && !adding && <p>Your shop is empty.</p>}
      {listings.data && listings.data.length > 0 && (
        <ul className="item-list">
          {listings.data.map((l) =>
            editing === l.id ? (
              <li key={l.id}>
                <ListingForm current={l} onDone={() => setEditing(null)} />
              </li>
            ) : (
              <li key={l.id}>
                <div>
                  <strong>{l.title}</strong>
                  <div className="muted">
                    {conditionLabels[l.condition]}
                    {l.size && ` · ${sizeLabels[l.size]}`} · {stockLabel(l)}
                  </div>
                </div>
                <div className="place-meta">
                  <strong>{formatPrice(l.price_cents, l.currency)}</strong>
                  <button
                    type="button"
                    className="button button-secondary button-small"
                    onClick={() => setEditing(l.id)}
                    aria-label={`Edit ${l.title}`}
                  >
                    Edit
                  </button>
                </div>
              </li>
            ),
          )}
        </ul>
      )}
    </section>
  )
}

function stockLabel(l: Listing): string {
  if (l.status === 'withdrawn') return 'Withdrawn'
  if (l.quantity === 0) return 'Sold out'
  return `${l.quantity} in stock`
}

function ListingForm({ current, onDone }: { current?: Listing; onDone(): void }) {
  const queryClient = useQueryClient()
  const categories = useQuery({ queryKey: ['categories'], queryFn: ({ signal }) => catalogApi.categories(signal) })
  const save = useMutation({
    mutationFn: (input: ListingInput) => (current ? shopApi.update(current.id, input) : shopApi.create(input)),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: mineKey })
      onDone()
    },
  })

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    const text = (name: string) => String(form.get(name) ?? '').trim()
    const input: ListingInput = {
      category: text('category'),
      title: text('title'),
      species: text('species') as Species,
      condition: text('condition') as Condition,
      quantity: Number(form.get('quantity')),
      // Pesos in the form, centavos in the API.
      price_cents: Math.round(Number(form.get('price')) * 100),
    }
    if (text('size')) input.size = text('size') as Size
    if (text('description')) input.description = text('description')
    if (current) input.status = text('status') as ListingStatus
    save.mutate(input)
  }

  return (
    <form onSubmit={onSubmit} className="form" aria-label={current ? `Edit ${current.title}` : 'New shop item'}>
      <label>
        What is it?
        <input name="title" required maxLength={120} defaultValue={current?.title} placeholder="Collar de cuero" />
      </label>
      <div className="form-row">
        <label>
          Category
          <select name="category" required defaultValue={current?.category ?? ''} disabled={!categories.data}>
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
          <select name="species" defaultValue={current?.species ?? 'any'}>
            {labelOptions(speciesLabels)}
          </select>
        </label>
        <label>
          Condition
          <select name="condition" required defaultValue={current?.condition ?? ''}>
            <option value="" disabled>
              Choose…
            </option>
            {labelOptions(conditionLabels)}
          </select>
        </label>
        <label>
          Size
          <select name="size" defaultValue={current?.size ?? ''}>
            <option value="">Not sized</option>
            {labelOptions(sizeLabels)}
          </select>
        </label>
      </div>
      <div className="form-row">
        <div className="field">
          <label>
            Price (MXN)
            <input
              name="price"
              type="number"
              min={0}
              max={1000}
              step={0.5}
              required
              defaultValue={current ? current.price_cents / 100 : ''}
              aria-describedby="price-hint"
            />
          </label>
          <span id="price-hint" className="hint">
            Up to $1,000. 0 gives it away.
          </span>
        </div>
        <label>
          In stock
          <input
            name="quantity"
            type="number"
            min={current ? 0 : 1}
            max={1000}
            defaultValue={current?.quantity ?? 1}
            required
          />
        </label>
        {current && (
          <label>
            Shown in the shop
            <select name="status" defaultValue={current.status}>
              <option value="active">Yes</option>
              <option value="withdrawn">No, withdrawn</option>
            </select>
          </label>
        )}
      </div>
      <label>
        Description <span className="hint">(optional)</span>
        <textarea name="description" rows={2} maxLength={2000} defaultValue={current?.description ?? ''} />
      </label>
      <FormError error={categories.error ?? save.error} />
      <div className="actions">
        <button type="submit" className="button" disabled={save.isPending || !categories.data}>
          {save.isPending ? 'Saving…' : current ? 'Save' : 'Add to shop'}
        </button>
        <button type="button" className="button button-secondary" onClick={onDone}>
          Cancel
        </button>
      </div>
    </form>
  )
}
