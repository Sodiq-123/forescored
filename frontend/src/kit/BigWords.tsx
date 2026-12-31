import { useMemo, type CSSProperties } from 'react'
import { svgPath, type Point } from '../stage/geometry'
import { useViewport } from '../stage/hooks'
import { textWidth } from '../stage/ink'
import { random } from '../stage/noise'
import { BIG_SPACING, OVER } from './big'
import './kit.css'

/** A price wandering along the middle of the letters. Everything in em. */
function wander(width: number, seed: number): Point[] {
  const next = random(seed), slow = next() * 6, points: Point[] = []
  for (let x = -OVER; x < width + OVER + 0.16; x += 0.16) points.push([x, -0.27 + Math.sin(slow + (x / width) * 5) * 0.05 + (next() - 0.5) * 0.11])
  return points
}

/**
 * Words set large, on one line, that a price can cross out. `gone` is how far through them it has got: 0 leaves them
 * standing, 0.5 is halfway, 1 is through. The letters change where the line is. It moves when `gone` changes.
 * Say in text what the crossing-out means: a screen reader gets only the words.
 */
export function BigWords({ text, size, gone = 0, seed = 907, delay = 0, className = '' }: { text: string; size?: number; gone?: number; seed?: number; delay?: number; className?: string }) {
  const { fonts } = useViewport()
  const width = fonts ? textWidth(text, 600, BIG_SPACING) : 0
  const line = useMemo(() => (width ? svgPath(wander(width, seed).map(([x, y]): Point => [x * 100, y * 100])) : ''), [width, seed])
  const all = width + OVER * 2
  return (
    <span className={`big-words ${className}`} style={{ fontSize: size, '--through': `${gone > 0 ? gone * all - OVER : -2 * OVER}em`, '--wait': `${delay}ms` } as CSSProperties}>
      {line && <i aria-hidden="true"><svg viewBox={`${-OVER * 100} -100 ${all * 100} 130`} style={{ width: `${all}em` }}><path d={line} /></svg></i>}
      <span className="big-letters">{text}</span>
    </span>
  )
}
