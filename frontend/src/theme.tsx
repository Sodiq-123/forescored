import { useEffect, useSyncExternalStore } from 'react'
import type { Prefs, ThemeChoice } from './api'

const KEY = 'look' // localStorage: { theme }, read by index.html before first paint
const BAR = { light: '#cbd6f8', dark: '#29284a' } // the browser's own bar, --sky in tokens.css
const dark = () => window.matchMedia('(prefers-color-scheme: dark)')

let version = 0
const listeners = new Set<() => void>()

/** Applies light or dark to the page and remembers the choice on this device. */
export function applyLook(theme: ThemeChoice) {
  const resolved = theme === 'auto' ? (dark().matches ? 'dark' : 'light') : theme
  document.documentElement.dataset.theme = resolved
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', BAR[resolved])
  try {
    localStorage.setItem(KEY, JSON.stringify({ theme }))
  } catch {
    /* private mode: the look still applies for this visit */
  }
  version++
  listeners.forEach((l) => l())
}

/** Keeps the page in step with the person's saved look, and with the
 * system setting while they're on "auto". */
export function useLookSync(prefs: Prefs | undefined) {
  const theme = prefs?.theme ?? 'auto'
  useEffect(() => {
    applyLook(theme)
    if (theme !== 'auto') return
    const mq = dark()
    const on = () => applyLook(theme)
    mq.addEventListener('change', on)
    return () => mq.removeEventListener('change', on)
  }, [theme])
}

/** Changes whenever the look changes, for things drawn with fixed colours (charts). */
export function useLookVersion() {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
    () => version,
  )
}

let probe: HTMLSpanElement | null = null
let ctx: CanvasRenderingContext2D | null = null

/** Resolves a colour token (which may use color-mix) to plain #rrggbb, for
 * canvas charts that can't read CSS variables. */
export function cssColor(name: string): string {
  if (!probe) {
    probe = document.createElement('span')
    probe.style.display = 'none'
    document.body.appendChild(probe)
  }
  probe.style.color = `var(${name})`
  const computed = getComputedStyle(probe).color
  // Paint it on one pixel and read the result back: works for any colour
  // syntax the browser understands (color(), color-mix(), oklch…), which
  // the chart library can't parse itself.
  if (!ctx) {
    const c = document.createElement('canvas')
    c.width = c.height = 1
    ctx = c.getContext('2d', { willReadFrequently: true })
  }
  if (!ctx) return computed
  ctx.clearRect(0, 0, 1, 1)
  ctx.fillStyle = computed
  ctx.fillRect(0, 0, 1, 1)
  const [r, g, b] = ctx.getImageData(0, 0, 1, 1).data
  return '#' + [r, g, b].map((v) => v.toString(16).padStart(2, '0')).join('')
}

/** #rrggbb plus an opacity as rgba(). */
export function withAlpha(hex: string, a: number): string {
  const m = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i.exec(hex)
  if (!m) return hex
  return `rgba(${parseInt(m[1], 16)}, ${parseInt(m[2], 16)}, ${parseInt(m[3], 16)}, ${a})`
}
