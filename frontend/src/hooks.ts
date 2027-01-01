import { useCallback, useEffect, useRef, useState, type RefObject } from 'react'
import { useLocation } from 'react-router-dom'

/** Runs requests so that only the newest one is applied: an older, slower
 * reply can't overwrite a newer one, and nothing is applied after the page
 * closes. The returned promise always settles. */
export function useLatest() {
  const newest = useRef(0)
  useEffect(() => () => { newest.current++ }, [])
  return useCallback(<T>(request: Promise<T>, onValue: (v: T) => void, onError: (e: Error) => void): Promise<void> => {
    const id = ++newest.current
    return request.then(
      (v) => { if (id === newest.current) onValue(v) },
      (e: Error) => { if (id === newest.current) onError(e) },
    )
  }, [])
}

/** The time, kept up while a page stays open. */
export function useNow(every = 30_000) {
  const [now, setNow] = useState(() => new Date())
  useEffect(() => {
    const id = setInterval(() => setNow(new Date()), every)
    return () => clearInterval(id)
  }, [every])
  return now
}

/** Open/closed state for menus and sheets that closes when the page changes. */
export function useOpenOnPage() {
  const { pathname } = useLocation()
  const [open, setOpen] = useState(false)
  const [at, setAt] = useState(pathname)
  if (at !== pathname) {
    setAt(pathname)
    setOpen(false)
  }
  return [open, setOpen] as const
}

/** Calls close on Escape, or on a press outside the element. */
export function useDismiss(ref: RefObject<HTMLElement | null>, close: () => void) {
  const latest = useRef(close)
  useEffect(() => { latest.current = close })
  useEffect(() => {
    const press = (e: MouseEvent) => { if (ref.current && !ref.current.contains(e.target as Node)) latest.current() }
    const key = (e: KeyboardEvent) => { if (e.key === 'Escape') latest.current() }
    document.addEventListener('mousedown', press)
    document.addEventListener('keydown', key)
    return () => {
      document.removeEventListener('mousedown', press)
      document.removeEventListener('keydown', key)
    }
  }, [ref])
}
