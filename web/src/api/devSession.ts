import { session } from './session'

const APPLIED = 'bc.devSessionApplied'

/**
 * Development only: starts the browser logged in with the session that
 * `npm run dev` made for the development user (scripts/dev-session.mjs).
 *
 * Each session is used once, and only when nobody is logged in, so logging out
 * or in as someone else sticks until the dev server makes a new session.
 */
export function applyDevSession(token: string | undefined = import.meta.env.VITE_DEV_SESSION) {
  if (!token || localStorage.getItem(APPLIED) === token) return
  localStorage.setItem(APPLIED, token)
  if (!session.getToken()) session.setToken(token)
}
