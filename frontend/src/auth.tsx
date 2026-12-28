import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { ApiError, auth, type Me } from './api'
import { AuthContext } from './session'

export function AuthProvider({ children }: { children: ReactNode }) {
  const [me, setMe] = useState<Me | null | undefined>(undefined)
  const [loadError, setLoadError] = useState('')
  const refresh = useCallback(async () => {
    try {
      setMe(await auth.me())
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) setMe(null)
      else throw e
    }
  }, [])
  // A server that can't be reached doesn't mean the person is signed out.
  const load = useCallback(() => {
    refresh().then(() => setLoadError(''), (e: Error) => setLoadError(e.message || 'no reply'))
  }, [refresh])
  useEffect(() => {
    load() // oxlint-disable-line react/set-state-in-effect -- it sets state only once the server has replied
    const out = () => setMe(null)
    window.addEventListener('auth:signed-out', out)
    return () => window.removeEventListener('auth:signed-out', out)
  }, [load])
  const signOut = useCallback(async () => {
    try {
      await auth.logout()
    } catch (e) {
      // The session is still open on the server, so don't show it as closed.
      alert(`Couldn’t sign you out: ${(e as Error).message}`)
      return
    }
    setMe(null)
  }, [])
  return <AuthContext.Provider value={{ me, loadError, setMe, refresh, retry: load, signOut }}>{children}</AuthContext.Provider>
}
