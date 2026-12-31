import { useCallback, useEffect, useState } from 'react'

const A_DAY = 105 // ms

/** Runs from 0 to 1 while the month plays out, a day at a time. With reduced motion it's over at once. */
export function useReveal(days: number, wanted: boolean) {
  const [share, setShare] = useState(() => (!wanted || matchMedia('(prefers-reduced-motion: reduce)').matches ? 1 : 0))
  const running = share < 1
  useEffect(() => {
    if (!running) return
    const takes = Math.max(700, days * A_DAY)
    let frame = 0, started = 0
    const tick = (now: number) => {
      started ||= now + 350 // a breath before it starts
      setShare(Math.min(1, Math.max(0, now - started) / takes))
      frame = requestAnimationFrame(tick)
    }
    frame = requestAnimationFrame(tick)
    // Frames stop in a tab nobody is looking at.
    const late = setTimeout(() => setShare(1), takes + 1500)
    return () => {
      cancelAnimationFrame(frame)
      clearTimeout(late)
    }
  }, [running, days])
  const skip = useCallback(() => setShare(1), [])
  return { share, running, skip }
}
