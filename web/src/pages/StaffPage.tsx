import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { staffApi, type ReviewDecision } from '../api/endpoints'
import type { Association, AssociationStatus } from '../api/types'
import { FormError } from '../components/FormError'
import { associationStatusLabels } from '../lib/labels'

const statuses: AssociationStatus[] = ['pending', 'verified', 'rejected', 'suspended']

/** What staff can do from each status, and whether the association must be told why. */
const actions: Record<AssociationStatus, { decision: ReviewDecision; label: string; needsNote: boolean }[]> = {
  pending: [
    { decision: 'verified', label: 'Verify', needsNote: false },
    { decision: 'rejected', label: 'Ask for changes', needsNote: true },
  ],
  rejected: [{ decision: 'verified', label: 'Verify', needsNote: false }],
  verified: [{ decision: 'suspended', label: 'Suspend', needsNote: true }],
  suspended: [{ decision: 'verified', label: 'Reinstate', needsNote: false }],
}

/** Platform staff verify associations before members can see them. */
export function StaffPage() {
  const [status, setStatus] = useState<AssociationStatus>('pending')
  const associations = useQuery({
    queryKey: ['staff', 'associations', status],
    queryFn: ({ signal }) => staffApi.associations(status, signal),
  })

  return (
    <section className="card">
      <div className="card-header">
        <h1>Review associations</h1>
        <label>
          Show{' '}
          <select value={status} onChange={(e) => setStatus(e.target.value as AssociationStatus)}>
            {statuses.map((s) => (
              <option key={s} value={s}>
                {associationStatusLabels[s]}
              </option>
            ))}
          </select>
        </label>
      </div>
      {associations.isPending && <p className="muted">Loading…</p>}
      <FormError error={associations.error} />
      {associations.data?.length === 0 && <p>No associations here.</p>}
      {associations.data && associations.data.length > 0 && (
        <ul className="item-list">
          {associations.data.map((a) => (
            <Review key={a.id} association={a} />
          ))}
        </ul>
      )}
    </section>
  )
}

function Review({ association: a }: { association: Association }) {
  const queryClient = useQueryClient()
  const [note, setNote] = useState('')
  const [noteMissing, setNoteMissing] = useState(false)
  const review = useMutation({
    mutationFn: (decision: ReviewDecision) => staffApi.review(a.id, { status: decision, note: note.trim() }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['staff', 'associations'] }),
  })
  const options = actions[a.status]
  const noteId = `note-${a.id}`

  function decide(decision: ReviewDecision, needsNote: boolean) {
    if (needsNote && !note.trim()) {
      setNoteMissing(true)
      return
    }
    review.mutate(decision)
  }

  return (
    <li>
      <article aria-labelledby={`assoc-${a.id}`} className="form">
        <div className="card-header">
          <h2 id={`assoc-${a.id}`}>{a.name}</h2>
          <span className="muted">
            Registered{' '}
            {new Date(a.created_at).toLocaleDateString(undefined, {
              dateStyle: 'medium',
            })}
          </span>
        </div>
        <dl className="details">
          <dt>Legal name</dt>
          <dd>{a.legal_name ?? '—'}</dd>
          <dt>RFC</dt>
          <dd>{a.tax_id ?? '—'}</dd>
          <dt>Account</dt>
          <dd>{a.account_name ? `${a.account_name} · ${a.account_email}` : '— (made by the demo seed)'}</dd>
          <dt>Contact</dt>
          <dd>{[a.contact_email, a.contact_phone].filter(Boolean).join(' · ') || '—'}</dd>
          <dt>Website</dt>
          <dd>
            {a.website ? (
              <a href={a.website} target="_blank" rel="noopener noreferrer nofollow">
                {a.website}
              </a>
            ) : (
              '—'
            )}
          </dd>
          <dt>Address</dt>
          <dd>{[a.address_line, a.city, a.country].filter(Boolean).join(', ')}</dd>
          {a.review_note && (
            <>
              <dt>Last note</dt>
              <dd className="pre-line">{a.review_note}</dd>
            </>
          )}
        </dl>
        {a.description && <p className="pre-line">{a.description}</p>}
        {options.some((o) => o.needsNote) && (
          <label htmlFor={noteId}>
            Note for the association <span className="hint">(needed to ask for changes or suspend)</span>
            <textarea
              id={noteId}
              rows={2}
              maxLength={500}
              value={note}
              onChange={(e) => {
                setNote(e.target.value)
                setNoteMissing(false)
              }}
            />
          </label>
        )}
        {noteMissing && (
          <p className="form-error" role="alert">
            Write a note so the association knows what to fix.
          </p>
        )}
        <FormError error={review.error} />
        <div className="actions">
          {options.map((o) => (
            <button
              key={o.decision}
              type="button"
              className={o.needsNote ? 'button button-secondary' : 'button'}
              disabled={review.isPending}
              onClick={() => decide(o.decision, o.needsNote)}
              aria-label={`${o.label} ${a.name}`}
            >
              {o.label}
            </button>
          ))}
        </div>
      </article>
    </li>
  )
}
