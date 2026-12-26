import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { associationsApi, type AssociationInput } from '../api/endpoints'
import type { Association } from '../api/types'
import { AssociationForm } from '../components/AssociationForm'
import { FormError } from '../components/FormError'
import { GoldMembersManager } from '../components/GoldMembership'
import { ShopManager } from '../components/ShopManager'
import { associationStatusLabels } from '../lib/labels'

const mineKey = ['association', 'mine'] as const

/** An association account's home: register the association, then follow its review. */
export function AssociationPage() {
  const mine = useQuery({
    queryKey: mineKey,
    queryFn: ({ signal }) => associationsApi.mine(signal),
  })

  if (mine.isPending) return <p className="muted">Loading…</p>
  if (mine.error) return <FormError error={mine.error} />
  if (!mine.data) return <Register />
  return (
    <>
      <Status association={mine.data} />
      {mine.data.status === 'verified' && (
        <>
          <GoldMembersManager />
          <ShopManager />
        </>
      )}
    </>
  )
}

function Register() {
  const queryClient = useQueryClient()
  const create = useMutation({
    mutationFn: associationsApi.create,
    onSuccess: (a) => queryClient.setQueryData(mineKey, a),
  })

  return (
    <section className="card wide">
      <h1>Tell us about your association</h1>
      <p className="muted">
        Step 2 of 2. Our team checks these details before members can find you, usually within a few days.
      </p>
      <AssociationForm
        submitLabel="Send for review"
        pending={create.isPending}
        error={create.error}
        onSubmit={(input: AssociationInput) => create.mutate(input)}
      />
    </section>
  )
}

function Status({ association: a }: { association: Association }) {
  const queryClient = useQueryClient()
  const [editing, setEditing] = useState(false)
  const update = useMutation({
    mutationFn: associationsApi.update,
    onSuccess: (updated) => {
      queryClient.setQueryData(mineKey, updated)
      setEditing(false)
    },
  })

  if (editing) {
    return (
      <section className="card wide">
        <h1>Edit {a.name}</h1>
        {a.status === 'rejected' && <p className="muted">Saving sends the association back for review.</p>}
        <AssociationForm
          current={a}
          submitLabel={a.status === 'rejected' ? 'Send for review again' : 'Save'}
          pending={update.isPending}
          error={update.error}
          onSubmit={(input) => update.mutate(input)}
          onCancel={() => setEditing(false)}
        />
      </section>
    )
  }

  return (
    <section className="card wide">
      <div className="card-header">
        <h1>{a.name}</h1>
        <span className={a.status === 'verified' ? 'badge' : 'badge badge-warn'}>
          {associationStatusLabels[a.status]}
        </span>
      </div>
      <StatusNotice association={a} />
      <dl className="details">
        {a.legal_name && (
          <>
            <dt>Legal name</dt>
            <dd>{a.legal_name}</dd>
          </>
        )}
        {a.tax_id && (
          <>
            <dt>RFC</dt>
            <dd>{a.tax_id}</dd>
          </>
        )}
        <dt>Address</dt>
        <dd>{a.address_line ?? a.city ?? '—'}</dd>
        {a.contact_email && (
          <>
            <dt>Contact email</dt>
            <dd>{a.contact_email}</dd>
          </>
        )}
        {a.contact_phone && (
          <>
            <dt>Phone</dt>
            <dd>{a.contact_phone}</dd>
          </>
        )}
        {a.website && (
          <>
            <dt>Website</dt>
            <dd>{a.website}</dd>
          </>
        )}
        <dt>Registered</dt>
        <dd>
          {new Date(a.created_at).toLocaleDateString(undefined, {
            dateStyle: 'long',
          })}
        </dd>
      </dl>
      {a.description && <p className="pre-line">{a.description}</p>}
      {a.status !== 'suspended' && (
        <button type="button" className="button button-secondary" onClick={() => setEditing(true)}>
          {a.status === 'rejected' ? 'Edit and send again' : 'Edit details'}
        </button>
      )}
    </section>
  )
}

function StatusNotice({ association: a }: { association: Association }) {
  switch (a.status) {
    case 'pending':
      return (
        <p className="notice" role="status">
          We're reviewing your association. Members will find it once it's verified.
        </p>
      )
    case 'verified':
      return (
        <p className="notice" role="status">
          Your association is verified. Members nearby can see it and offer the items you need.
        </p>
      )
    case 'rejected':
      return (
        <div className="notice" role="alert">
          <p>Our team asked for changes before verifying the association:</p>
          <p className="pre-line">
            <strong>{a.review_note}</strong>
          </p>
          <p>Edit the details and send them again.</p>
        </div>
      )
    case 'suspended':
      return (
        <div className="notice" role="alert">
          <p>Your association is suspended and hidden from members.</p>
          {a.review_note && (
            <p className="pre-line">
              <strong>{a.review_note}</strong>
            </p>
          )}
          <p>Contact the platform team to resolve it.</p>
        </div>
      )
  }
}
