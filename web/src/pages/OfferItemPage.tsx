import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate, useParams } from 'react-router'
import { donationsApi } from '../api/endpoints'
import type { Item, NearbyNeed, PickupLocation } from '../api/types'
import { FormError } from '../components/FormError'
import { formatDistance } from '../lib/format'
import { activeMatchStatuses, sizeLabels, speciesLabels, urgencyLabels } from '../lib/labels'

export function OfferItemPage() {
  const { itemId } = useParams()
  const items = useQuery({ queryKey: ['items'], queryFn: ({ signal }) => donationsApi.items(signal) })
  const matches = useQuery({ queryKey: ['matches'], queryFn: ({ signal }) => donationsApi.matches(signal) })
  const locations = useQuery({ queryKey: ['locations'], queryFn: ({ signal }) => donationsApi.locations(signal) })

  const item = items.data?.find((i) => i.id === itemId)
  const pickup = locations.data?.find((l) => l.id === item?.pickup_location_id) ?? locations.data?.[0]
  const activeOffer = matches.data?.find((m) => m.item_id === itemId && activeMatchStatuses.includes(m.status))
  const error = items.error ?? matches.error ?? locations.error

  let body
  if (error) body = <FormError error={error} />
  else if (items.isPending || matches.isPending || locations.isPending) body = <p className="muted">Loading…</p>
  else if (!item) body = <p>This item doesn't exist, or it isn't yours.</p>
  else if (activeOffer) body = <p>This item is already offered to {activeOffer.refuge_name}.</p>
  else if (item.status !== 'available') body = <p>Only available items can be offered.</p>
  else if (!pickup) body = <p>Add a pickup location first, by listing an item.</p>
  else body = <Needs item={item} pickup={pickup} />

  return (
    <section className="card">
      <h1>Offer {item ? `“${item.title}”` : 'an item'}</h1>
      {body}
      <p>
        <Link to="/items">Back to my items</Link>
      </p>
    </section>
  )
}

function Needs({ item, pickup }: { item: Item; pickup: PickupLocation }) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const query = {
    lat: pickup.lat,
    lng: pickup.lng,
    category: item.category,
    species: item.species,
    size: item.size,
  }
  const needs = useQuery({
    queryKey: ['needs', 'nearby', query],
    queryFn: ({ signal }) => donationsApi.nearbyNeeds(query, signal),
    // Without a size the API still lists needs that name one, but refuses the offer.
    select: (data) => data.filter((need) => need.size === null || need.size === item.size),
  })
  const offer = useMutation({
    mutationFn: (need: NearbyNeed) => donationsApi.proposeMatch({ item_id: item.id, need_id: need.id }),
    onSuccess: async (match) => {
      await queryClient.invalidateQueries({ queryKey: ['matches'] })
      navigate('/items', { state: { offeredTo: match.refuge_name } })
    },
  })

  return (
    <>
      <p className="muted">
        Requests from refuges within 15 km of {pickup.label} that this item fits, most urgent first.
      </p>
      {needs.isPending && <p className="muted">Searching…</p>}
      <FormError error={needs.error ?? offer.error} />
      {needs.data?.length === 0 && (
        <p>No refuge nearby is asking for this right now. Your item stays listed, so you can try again later.</p>
      )}
      {needs.data && needs.data.length > 0 && (
        <ul className="item-list">
          {needs.data.map((need) => {
            const count = Math.min(item.quantity, need.still_needed)
            return (
              <li key={need.id}>
                <div>
                  <strong>{need.title}</strong>
                  {need.urgency === 'high' && <span className="badge badge-warn">{urgencyLabels.high}</span>}
                  <div>
                    {need.refuge_name}
                    {need.refuge_verified && <span className="badge">Verified</span>}
                    <span className="muted"> · {formatDistance(need.distance_m)}</span>
                  </div>
                  <div className="muted">
                    {[
                      `Needs ${need.still_needed} more`,
                      speciesLabels[need.species],
                      need.size ? sizeLabels[need.size] : 'Any size',
                    ].join(' · ')}
                  </div>
                  {need.description && <p className="need-description">{need.description}</p>}
                </div>
                <button
                  type="button"
                  className="button button-small"
                  disabled={offer.isPending}
                  onClick={() => offer.mutate(need)}
                  aria-label={`Offer ${count} to ${need.refuge_name}: ${need.title}`}
                >
                  {offer.isPending && offer.variables?.id === need.id ? 'Sending…' : `Offer ${count}`}
                </button>
              </li>
            )
          })}
        </ul>
      )}
    </>
  )
}
