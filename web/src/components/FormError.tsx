import { ApiError } from '../api/client'
import { LocationError } from '../lib/geolocation'

/** Shows why a request failed, in words a person can act on. */
export function FormError({ error }: { error: unknown }) {
  if (!error) return null
  const message = error instanceof ApiError || error instanceof LocationError ? error.message : 'Something went wrong. Please try again.'
  return (
    <p className="form-error" role="alert">
      {capitalize(message)}
    </p>
  )
}

const capitalize = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)
