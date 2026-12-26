import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { friendsApi } from '../api/endpoints'
import type { Friend } from '../api/types'
import { FormError } from '../components/FormError'

const friendsKey = ['friends'] as const

/** A member's friends, and friend requests both ways. */
export function FriendsPage() {
  const friends = useQuery({ queryKey: friendsKey, queryFn: ({ signal }) => friendsApi.list(signal) })
  const incoming = friends.data?.filter((f) => f.status === 'incoming') ?? []
  const accepted = friends.data?.filter((f) => f.status === 'friends') ?? []
  const outgoing = friends.data?.filter((f) => f.status === 'outgoing') ?? []

  return (
    <section className="card wide">
      <h1>Friends</h1>
      <AddFriendForm />
      {friends.isPending && <p className="muted">Loading…</p>}
      <FormError error={friends.error} />

      {incoming.length > 0 && (
        <FriendList title="Asking to be your friend" friends={incoming} />
      )}
      {friends.data && (
        <FriendList
          title="Your friends"
          friends={accepted}
          empty="No friends yet. Add someone by the email they signed up with."
        />
      )}
      {outgoing.length > 0 && <FriendList title="Waiting for an answer" friends={outgoing} />}
    </section>
  )
}

function AddFriendForm() {
  const queryClient = useQueryClient()
  const [email, setEmail] = useState('')
  const [added, setAdded] = useState<Friend | null>(null)
  const add = useMutation({
    mutationFn: friendsApi.add,
    onSuccess: async (friend) => {
      setAdded(friend)
      setEmail('')
      await queryClient.invalidateQueries({ queryKey: friendsKey })
    },
  })

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    setAdded(null)
    add.mutate(email.trim())
  }

  return (
    <form className="form" onSubmit={onSubmit}>
      <div className="field">
        <label htmlFor="friend-email">Add a friend</label>
        <div className="inline-form">
          <input
            id="friend-email"
            type="email"
            required
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            placeholder="their.email@example.com"
            aria-describedby="friend-email-hint"
          />
          <button type="submit" className="button" disabled={add.isPending}>
            {add.isPending ? 'Sending…' : 'Send request'}
          </button>
        </div>
        <span id="friend-email-hint" className="hint">
          The email they signed up with. They'll see your name, never your email.
        </span>
      </div>
      <FormError error={add.error} />
      {added && (
        <p className="notice" role="status">
          {added.status === 'friends'
            ? `You and ${added.display_name} are now friends.`
            : `Request sent to ${added.display_name}.`}
        </p>
      )}
    </form>
  )
}

function FriendList({ title, friends, empty }: { title: string; friends: Friend[]; empty?: string }) {
  const id = `friends-${title.replace(/\W+/g, '-').toLowerCase()}`
  return (
    <>
      <h2 id={id} className="section-title">
        {title}
      </h2>
      {friends.length === 0 && empty && <p className="muted">{empty}</p>}
      {friends.length > 0 && (
        <ul className="item-list" aria-labelledby={id}>
          {friends.map((f) => (
            <FriendRow key={f.user_id} friend={f} />
          ))}
        </ul>
      )}
    </>
  )
}

const since = (iso: string) => new Date(iso).toLocaleDateString(undefined, { dateStyle: 'medium' })

function FriendRow({ friend: f }: { friend: Friend }) {
  const queryClient = useQueryClient()
  const refresh = () => queryClient.invalidateQueries({ queryKey: friendsKey })
  const accept = useMutation({ mutationFn: () => friendsApi.accept(f.user_id), onSuccess: refresh })
  const remove = useMutation({ mutationFn: () => friendsApi.remove(f.user_id), onSuccess: refresh })
  const busy = accept.isPending || remove.isPending
  const removeLabel = { incoming: 'Decline', friends: 'Remove', outgoing: 'Cancel request' }[f.status]

  return (
    <li>
      <div>
        <strong>{f.display_name}</strong>
        <div className="muted">
          {f.status === 'friends' ? `Friends since ${since(f.since)}` : `Asked on ${since(f.since)}`}
        </div>
        <FormError error={accept.error ?? remove.error} />
      </div>
      <div className="actions">
        {f.status === 'incoming' && (
          <button
            type="button"
            className="button button-small"
            disabled={busy}
            onClick={() => accept.mutate()}
            aria-label={`Accept ${f.display_name}`}
          >
            Accept
          </button>
        )}
        <button
          type="button"
          className="button button-secondary button-small"
          disabled={busy}
          onClick={() => remove.mutate()}
          aria-label={`${removeLabel} ${f.display_name}`}
        >
          {removeLabel}
        </button>
      </div>
    </li>
  )
}
