import { createContext, useContext } from 'react'
import type { LoginInput, SignupInput } from '../api/endpoints'
import type { User } from '../api/types'

export interface AuthState {
  /** The logged-in user, or null. */
  user: User | null
  /** True while a stored token is being checked on page load. */
  loading: boolean
  login(input: LoginInput): Promise<User>
  signup(input: SignupInput): Promise<User>
  /** Creates an association's login; its details are registered next. */
  signupAssociation(input: SignupInput): Promise<User>
  logout(): Promise<void>
  /** Replaces the logged-in user after the API changed them, such as a setting. */
  updateUser(user: User): void
}

export const AuthContext = createContext<AuthState | null>(null)

export function useAuth(): AuthState {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used inside <AuthProvider>')
  return ctx
}
