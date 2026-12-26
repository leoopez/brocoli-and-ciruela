import { useQuery } from '@tanstack/react-query'
import { Link, useLocation } from 'react-router'
import { apiUrl } from '../api/client'
import { donationsApi } from '../api/endpoints'
import type { Item, Match } from '../api/types'
import { FormError } from '../components/FormError'
import {
  activeMatchStatuses,
  conditionLabels,
  itemStatusLabels,
  matchStatusLabels,
  sizeLabels,
  speciesLabels,
} from '../lib/labels'

export function MyItemsPage() {
  const items = useQuery({ queryKey: ['items'], queryFn: ({ signal }) => donationsApi.items(signal) })
  const matches = useQuery({ queryKey: ['matches'], queryFn: ({ signal }) => donationsApi.matches(signal) })
  const state = useLocation().state as {
    offeredTo?: string
    photosFailed?: { title: string; count: number }
  } | null
  const offeredTo = state?.offeredTo
  const photosFailed = state?.photosFailed

  return (
    <section className="card">
      <div className="card-header">
        <h1>My items</h1>
        <Link to="/items/new" className="button">
          List an item
        </Link>
      </div>
      {offeredTo && (
        <p className="notice" role="status">
          Your offer was sent to {offeredTo}. They'll see it in their requests.
        </p>
      )}
      {photosFailed && (
        <p className="notice" role="status">
          {photosFailed.title} is listed, but {photosFailed.count === 1 ? '1 photo' : `${photosFailed.count} photos`} couldn't
          be uploaded.
        </p>
      )}

      {items.isPending && <p className="muted">Loading…</p>}
      <FormError error={items.error ?? matches.error} />
      {items.data?.length === 0 && (
        <p>You haven't listed anything yet. List an item and we'll show you associations that need it.</p>
      )}
      {items.data && items.data.length > 0 && (
        <ul className="item-list">
          {items.data.map((item) => (
            <ItemRow key={item.id} item={item} offer={latestOffer(matches.data, item.id)} />
          ))}
        </ul>
      )}
    </section>
  )
}

function ItemRow({ item, offer }: { item: Item; offer: Match | undefined }) {
  const facts = [
    speciesLabels[item.species],
    item.size && sizeLabels[item.size],
    conditionLabels[item.condition],
    item.quantity > 1 && `${item.quantity} items`,
  ].filter(Boolean)
  const offerIsActive = offer && activeMatchStatuses.includes(offer.status)

  const cover = item.photos[0]

  return (
    <li>
      {cover ? (
        <img className="item-photo" src={apiUrl(cover.url)} alt="" />
      ) : (
        <div className="item-photo item-photo-empty" aria-hidden="true" />
      )}
      <div className="item-info">
        <strong>{item.title}</strong>
        {item.status !== 'available' && <span className="badge">{itemStatusLabels[item.status]}</span>}
        <div className="muted">{facts.join(' · ')}</div>
        {offer && (
          <div className="muted">
            Offered to {offer.association_name}: {matchStatusLabels[offer.status]}
          </div>
        )}
      </div>
      {item.status === 'available' && !offerIsActive && (
        <Link to={`/items/${item.id}/offer`} className="button button-secondary button-small">
          Offer to an association
        </Link>
      )}
    </li>
  )
}

/** The API lists offers newest first. */
const latestOffer = (matches: Match[] | undefined, itemId: string) => matches?.find((m) => m.item_id === itemId)
