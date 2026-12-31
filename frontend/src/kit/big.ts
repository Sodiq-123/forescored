import { useLayoutEffect, useRef, useState } from 'react'
import { textWidth } from '../stage/ink'

export const BIG_SPACING = -0.045 // em, as .big-words in kit.css
export const OVER = 0.12 // em the line runs past the words on each side

/** The largest size, in px, at which every one of these texts fits in `width`. */
export const fitSize = (texts: string[], width: number, most: number) =>
  Math.min(most, width / Math.max(...texts.map((t) => textWidth(t, 600, BIG_SPACING) + 0.04)))

/** Follows an element's width. 0 until it has been measured. */
export function useWidth<T extends HTMLElement>() {
  const ref = useRef<T>(null)
  const [width, setWidth] = useState(0)
  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    const measure = () => setWidth(el.clientWidth)
    measure()
    if (typeof ResizeObserver === 'undefined') return
    const watch = new ResizeObserver(measure)
    watch.observe(el)
    return () => watch.disconnect()
  }, [])
  return [ref, width] as const
}
