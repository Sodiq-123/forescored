import { useSyncExternalStore } from 'react'
import { FONT, forgetInk } from './ink'

export interface Viewport {
  width: number
  phone: boolean // the one-column layout; the same width as in the CSS
  fonts: number // 0 until the letters can be measured, then goes up if the font arrives late
}

const PHONE = 760
const SCROLLBAR = 24 // px, at most
const WAIT = 500 // ms to wait for the font before drawing with whatever there is

let now: Viewport = { width: 0, phone: false, fonts: 0 }
const listeners = new Set<() => void>()
const change = (next: Partial<Viewport>) => {
  now = { ...now, ...next }
  listeners.forEach((l) => l())
}

function start() {
  const resize = () => {
    // On a phone innerWidth grows with anything that sticks out, so the page's own width decides; on a computer it only lacks the scrollbar.
    const page = document.documentElement.clientWidth
    const width = window.innerWidth - page > SCROLLBAR ? page : window.innerWidth
    // Taking a full-page picture shrinks the window to nothing for a moment.
    if (width !== now.width && width > 200) change({ width, phone: width <= PHONE })
  }
  resize()
  window.addEventListener('resize', resize)
  const ready = () => {
    forgetInk()
    change({ fonts: now.fonts + 1 })
  }
  const late = setTimeout(ready, WAIT)
  if (!document.fonts) return
  Promise.all([400, 500].map((w) => document.fonts.load(`${w} 20px ${FONT}`))).then(() => {
    clearTimeout(late)
    ready()
  }, () => {})
}

let started = false
function subscribe(l: () => void) {
  listeners.add(l)
  if (!started) {
    started = true
    start()
  }
  return () => listeners.delete(l)
}

/** The window's width and whether letters can be measured: what a drawing depends on besides its data. */
export const useViewport = (): Viewport => useSyncExternalStore(subscribe, () => now)
