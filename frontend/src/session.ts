import { createContext, useContext } from 'react'
import type { Me } from './api'

export interface AuthState {
  /** undefined while loading, null when signed out */
  me: Me | null | undefined
  /** why the first load failed (the server couldn't be reached), if it did */
  loadError: string
  setMe: (m: Me | null) => void
  refresh: () => Promise<void>
  retry: () => void
  signOut: () => Promise<void>
}

export const AuthContext = createContext<AuthState | null>(null)

export function useAuth(): AuthState {
  const c = useContext(AuthContext)
  if (!c) throw new Error('useAuth outside AuthProvider')
  return c
}

/** The signed-in person (only use below the signed-in part of the app). */
export function useMe(): Me {
  const { me } = useAuth()
  if (!me) throw new Error('useMe while signed out')
  return me
}

export const useIsAdmin = () => useMe().user.role === 'admin'
