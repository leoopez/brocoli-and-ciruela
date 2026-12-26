import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { goldApi } from '../api/endpoints'
import type { GoldMember, GoldMembership, GoldStatus } from '../api/types'
import { goldStatusLabels } from '../lib/labels'
import { FormError } from './FormError'

const mineKey = ['gold', 'mine'] as const
const membersKey = ['gold', 'members'] as const

/** The member's gold memberships, shared by every component that shows them. */
function useMyGold() {
  return useQuery({ queryKey: mineKey, queryFn: ({ signal }) => goldApi.mine(signal) })
}

const goldBadge = (status: GoldStatus) => (status === 'active' ? 'badge badge-gold' : 'badge badge-warn')

/**
 * Where a member stands with one association, and a way to apply to be its
 * gold member. Shown next to each association a member finds.
 */
export function GoldApply({ associationId, associationName }: { associationId: string; associationName: string }) {
  const queryClient = useQueryClient()
  const mine = useMyGold()
  const [open, setOpen] = useState(false)
  const [message, setMessage] = useState('')
  const apply = useMutation({
    mutationFn: () => goldApi.apply(associationId, message.trim()),
    onSuccess: async () => {
      setOpen(false)
      setMessage('')
      await queryClient.invalidateQueries({ queryKey: mineKey })
    },
  })
  const current = mine.data?.find((g) => g.association_id === associationId)

  if (mine.isPending || mine.error) return null
  if (current && current.status !== 'declined') {
    return <span className={goldBadge(current.status)}>{goldStatusLabels[current.status]}</span>
  }
  if (!open) {
    return (
      <button
        type="button"
        className="button button-secondary button-small"
        onClick={() => setOpen(true)}
        aria-label={`Become a gold member of ${associationName}`}
      >
        Become a gold member
      </button>
    )
  }

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    apply.mutate()
  }

  return (
    <form className="form gold-apply" onSubmit={onSubmit} aria-label={`Apply to ${associationName}`}>
      <label>
        Message to {associationName} <span className="hint">(optional)</span>
        <textarea
          rows={2}
          maxLength={500}
          value={message}
          onChange={(e) => setMessage(e.target.value)}
          placeholder="Why you'd like to back them"
        />
      </label>
      <FormError error={apply.error} />
      <div className="actions">
        <button type="submit" className="button button-small" disabled={apply.isPending}>
          {apply.isPending ? 'Applying…' : 'Apply'}
        </button>
        <button type="button" className="button button-secondary button-small" onClick={() => setOpen(false)}>
          Cancel
        </button>
      </div>
    </form>
  )
}

/** The member's gold memberships and applications, on their account page. */
export function MyGoldMemberships() {
  const mine = useMyGold()

  return (
    <section aria-labelledby="gold-title">
      <h2 id="gold-title" className="section-title">
        Gold memberships
      </h2>
      <p className="muted">
        Back an association you care about: find it on the home page and apply. The association approves gold members.
      </p>
      {mine.isPending && <p className="muted">Loading…</p>}
      <FormError error={mine.error} />
      {mine.data?.length === 0 && <p>You haven't applied to any association yet.</p>}
      {mine.data && mine.data.length > 0 && (
        <ul className="item-list" aria-labelledby="gold-title">
          {mine.data.map((g) => (
            <MembershipRow key={g.id} membership={g} />
          ))}
        </ul>
      )}
    </section>
  )
}

function MembershipRow({ membership: g }: { membership: GoldMembership }) {
  const queryClient = useQueryClient()
  const leave = useMutation({
    mutationFn: () => goldApi.leave(g.association_id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: mineKey }),
  })
  const action = { pending: 'Withdraw', active: 'Leave', declined: null }[g.status]

  return (
    <li>
      <div>
        <strong>{g.association_name}</strong> <span className={goldBadge(g.status)}>{goldStatusLabels[g.status]}</span>
        <FormError error={leave.error} />
      </div>
      {action && (
        <button
          type="button"
          className="button button-secondary button-small"
          disabled={leave.isPending}
          onClick={() => leave.mutate()}
          aria-label={`${action} ${g.association_name}`}
        >
          {action}
        </button>
      )}
    </li>
  )
}

/** A verified association's gold members, and applications to approve or decline. */
export function GoldMembersManager() {
  const members = useQuery({ queryKey: membersKey, queryFn: ({ signal }) => goldApi.members(signal) })
  const pending = members.data?.filter((m) => m.status === 'pending') ?? []
  const active = members.data?.filter((m) => m.status === 'active') ?? []

  return (
    <section className="card wide" aria-labelledby="gold-members-title">
      <h2 id="gold-members-title">Gold members</h2>
      <p className="muted">
        Members who follow and back your association. They don't manage it. You see their name and how many donations
        they've handed you, never their contact details.
      </p>
      {members.isPending && <p className="muted">Loading…</p>}
      <FormError error={members.error} />
      {members.data && (
        <>
          <h3 className="section-title">Applications</h3>
          {pending.length === 0 ? (
            <p className="muted">No applications waiting.</p>
          ) : (
            <ul className="item-list" aria-label="Applications">
              {pending.map((m) => (
                <MemberRow key={m.id} member={m} />
              ))}
            </ul>
          )}
          <h3 className="section-title">
            {active.length === 1 ? '1 gold member' : `${active.length} gold members`}
          </h3>
          {active.length > 0 && (
            <ul className="item-list" aria-label="Gold members">
              {active.map((m) => (
                <MemberRow key={m.id} member={m} />
              ))}
            </ul>
          )}
        </>
      )}
    </section>
  )
}

function MemberRow({ member: m }: { member: GoldMember }) {
  const queryClient = useQueryClient()
  const decide = useMutation({
    mutationFn: (status: 'active' | 'declined') => goldApi.decide(m.id, status),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: membersKey }),
  })
  const donations = m.donations === 1 ? '1 donation to you' : `${m.donations} donations to you`
  const date = (iso: string) => new Date(iso).toLocaleDateString(undefined, { dateStyle: 'medium' })

  return (
    <li>
      <div>
        <strong>{m.display_name}</strong>
        <div className="muted">
          {donations} · member since {date(m.member_since)}
          {m.status === 'active' && m.decided_at && ` · gold since ${date(m.decided_at)}`}
        </div>
        {m.message && <p className="need-description pre-line">“{m.message}”</p>}
        <FormError error={decide.error} />
      </div>
      <div className="actions">
        {m.status === 'pending' && (
          <button
            type="button"
            className="button button-small"
            disabled={decide.isPending}
            onClick={() => decide.mutate('active')}
            aria-label={`Approve ${m.display_name}`}
          >
            Approve
          </button>
        )}
        <button
          type="button"
          className="button button-secondary button-small"
          disabled={decide.isPending}
          onClick={() => decide.mutate('declined')}
          aria-label={`${m.status === 'pending' ? 'Decline' : 'Remove'} ${m.display_name}`}
        >
          {m.status === 'pending' ? 'Decline' : 'Remove'}
        </button>
      </div>
    </li>
  )
}
