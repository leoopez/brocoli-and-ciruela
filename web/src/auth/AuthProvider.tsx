import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo, useSyncExternalStore, type ReactNode } from 'react'
import { authApi } from '../api/endpoints'
import { session } from '../api/session'
import type { AuthResponse } from '../api/types'
import { AuthContext, type AuthState } from './context'

const meKey = (token: string | null) => ['me', token] as const

export function AuthProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient()
  const token = useSyncExternalStore(session.subscribe, session.getToken)

  // With a stored token, ask the API who it belongs to. A rejected token is
  // cleared by the API client, which sets token to null and ends the query.
  const me = useQuery({
    queryKey: meKey(token),
    queryFn: ({ signal }) => authApi.me(signal),
    enabled: token !== null,
    staleTime: Infinity,
    retry: false,
  })

  const value = useMemo<AuthState>(() => {
    // Seed the cache before storing the token, so no /v1/me round trip follows.
    const start = (res: AuthResponse) => {
      queryClient.setQueryData(meKey(res.token), res.user)
      session.setToken(res.token)
      return res.user
    }
    return {
      user: token ? (me.data ?? null) : null,
      loading: token !== null && me.isPending,
      login: (input) => authApi.login(input).then(start),
      signup: (input) => authApi.signup(input).then(start),
      signupAssociation: (input) => authApi.signupAssociation(input).then(start),
      updateUser: (user) => queryClient.setQueryData(meKey(token), user),
      logout: async () => {
        try {
          await authApi.logout()
        } catch {
          // Already invalid or offline: forgetting the token locally is enough.
        }
        session.clear()
        queryClient.clear()
      },
    }
  }, [token, me.data, me.isPending, queryClient])

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}
