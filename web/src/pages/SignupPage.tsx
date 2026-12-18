import { useMutation } from '@tanstack/react-query'
import type { FormEvent } from 'react'
import { Link, Navigate, useNavigate } from 'react-router'
import type { SignupInput } from '../api/endpoints'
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
      role: form.get('role') as SignupInput['role'],
    })
  }

  return (
    <section className="card narrow">
      <h1>Create an account</h1>
      <form onSubmit={onSubmit} className="form">
        <fieldset className="choices">
          <legend>I want to</legend>
          <label className="choice">
            <input type="radio" name="role" value="owner" defaultChecked />
            Give away pet gear I no longer use
          </label>
          <label className="choice">
            <input type="radio" name="role" value="refuge_staff" />
            Get supplies for a refuge I work at
          </label>
        </fieldset>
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
    </section>
  )
}
