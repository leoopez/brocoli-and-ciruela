import { useMutation } from '@tanstack/react-query'
import type { FormEvent } from 'react'
import { Link, Navigate, useNavigate } from 'react-router'
import { useAuth } from '../auth/context'
import { FormError } from '../components/FormError'

export function SignupPage() {
  const { user, signup } = useAuth()
  const navigate = useNavigate()

  const mutation = useMutation({
    mutationFn: signup,
    onSuccess: () => navigate('/account', { replace: true }),
  })

  if (user && !mutation.isSuccess) return <Navigate to="/account" replace />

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
      <h1>Create an account</h1>
      <p className="muted">Give away pet gear you no longer use to animal associations near you.</p>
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
              aria-describedby="password-hint"
            />
          </label>
          <span id="password-hint" className="hint">
            At least 8 characters.
          </span>
        </div>
        <FormError error={mutation.error} />
        <button type="submit" className="button" disabled={mutation.isPending}>
          {mutation.isPending ? 'Creating account…' : 'Create account'}
        </button>
      </form>
      <p className="muted">
        Already have an account? <Link to="/login">Log in</Link>
      </p>
      <p className="muted">
        Signing up for an animal association? <Link to="/associations/signup">Register the association</Link>
      </p>
    </section>
  )
}
