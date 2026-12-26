import { useMutation } from '@tanstack/react-query'
import type { FormEvent } from 'react'
import { Link, Navigate, useNavigate } from 'react-router'
import { useAuth } from '../auth/context'
import { FormError } from '../components/FormError'

/**
 * Step 1 of an association's sign-up: the login its team will use. Step 2,
 * on /association, asks for the association's details, which staff then
 * verify.
 */
export function AssociationSignupPage() {
  const { user, signupAssociation } = useAuth()
  const navigate = useNavigate()

  const mutation = useMutation({
    mutationFn: signupAssociation,
    onSuccess: () => navigate('/association', { replace: true }),
  })

  if (user?.role === 'association' && !mutation.isSuccess) return <Navigate to="/association" replace />
  if (user && !mutation.isSuccess) {
    return (
      <section className="card narrow">
        <h1>Register an association</h1>
        <p>
          You're logged in as {user.display_name}. An association needs its own account: log out first, then come back
          to this page.
        </p>
      </section>
    )
  }

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    mutation.mutate({
      email: String(form.get('email')),
      password: String(form.get('password')),
      display_name: String(form.get('display_name')),
    })
  }

  return (
    <section className="card narrow">
      <h1>Register an association</h1>
      <p className="muted">
        Step 1 of 2: the account your association logs in with. Next you'll tell us about the association. Our team
        checks every association before members can see it.
      </p>
      <form onSubmit={onSubmit} className="form">
        <label>
          Your name
          <input name="display_name" autoComplete="name" required maxLength={80} />
        </label>
        <label>
          Email
          <input name="email" type="email" autoComplete="email" required />
        </label>
        <div className="field">
          <label>
            Password
            <input
              name="password"
              type="password"
              autoComplete="new-password"
              required
              minLength={8}
              maxLength={128}
              aria-describedby="association-password-hint"
            />
          </label>
          <span id="association-password-hint" className="hint">
            At least 8 characters.
          </span>
        </div>
        <FormError error={mutation.error} />
        <button type="submit" className="button" disabled={mutation.isPending}>
          {mutation.isPending ? 'Creating account…' : 'Continue'}
        </button>
      </form>
      <p className="muted">
        Want to donate instead? <Link to="/signup">Create a member account</Link>
      </p>
    </section>
  )
}
