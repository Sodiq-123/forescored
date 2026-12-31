import { useCallback, useEffect, useLayoutEffect, useMemo, useRef } from 'react'
import { upTo } from '../account/wallLayout'
import { useWidth } from '../kit/big'
import type { Subject } from '../forecasts/subject'
import type { HorizonKey } from '../stage/forecast'
import { svgPath, touches, type Box } from '../stage/geometry'
import { useViewport } from '../stage/hooks'
import { placeWords } from '../stage/words'
import { runLayout } from './runLayout'

const TAKES = 1900 // ms
const still = () => matchMedia('(prefers-reduced-motion: reduce)').matches

interface Props {
  subject: Subject
  horizon: HorizonKey
  after: number[] // the closes since, in per cent from the day's own
  bars: number
  label: string // what the drawing shows, for a screen reader
  day: string
  then: string // the price on the day
  due: string // when it was for, and the price if it has come
  now?: string // where the line stops, when it isn't due yet
}

/** The words as they'd have stood that day, and the price running into them. */
export function Run({ subject, horizon, after, bars, label, day, then, due, now }: Props) {
  const { phone, fonts } = useViewport()
  const [box, width] = useWidth<HTMLDivElement>()
  const svg = useRef<SVGSVGElement>(null)
  const letters = useRef<Box[][]>([])
  const frame = useRef(0)
  const played = useRef<unknown[]>([]) // it runs once for each result, not again when the window changes
  const height = phone ? 300 : 440
  const l = useMemo(() => (width && fonts ? runLayout(subject, horizon, after, bars, width, height, phone) : null), [subject, horizon, after, bars, width, height, phone, fonts])

  const draw = useCallback((x: number) => {
    if (!l || !box.current || !svg.current) return
    const line = upTo(l.line, x), end = line.at(-1) ?? l.line[0]
    svg.current.querySelector('path')!.setAttribute('d', svgPath(line))
    svg.current.querySelector('circle')!.setAttribute('transform', `translate(${Math.min(end[0], width - 9)} ${end[1]})`)
    box.current.querySelectorAll('.replay2-words').forEach((el, i) => el.classList.toggle('crossed', letters.current[i].some((b) => touches(line, l.stroke, b))))
  }, [l, box, width])

  useLayoutEffect(() => {
    if (!l || !box.current) return
    letters.current = l.claims.map((c, i) => placeWords(box.current!, box.current!.querySelectorAll<HTMLElement>('.replay2-words')[i], c, l.baselines[i]).letters)
    draw(played.current[0] === subject && played.current[1] === horizon ? width + 1 : l.x0)
  }, [l, box, draw, subject, horizon, width])
  useEffect(() => {
    if (!l) return
    if (still() || (played.current[0] === subject && played.current[1] === horizon)) return draw(width + 1)
    let started = 0
    const tick = (at: number) => {
      started ||= at + 350
      const k = Math.max(0, Math.min(1, (at - started) / TAKES))
      draw(l.x0 + (width + 1 - l.x0) * k)
      if (k < 1) frame.current = requestAnimationFrame(tick)
      else played.current = [subject, horizon]
    }
    frame.current = requestAnimationFrame(tick)
    // Frames stop in a tab nobody is looking at.
    const sure = setTimeout(() => { draw(width + 1); played.current = [subject, horizon] }, TAKES + 700)
    return () => { cancelAnimationFrame(frame.current); clearTimeout(sure) }
  }, [l, width, draw, subject, horizon])

  return (
    <figure className="replay2-run">
      <div className="replay2-field" ref={box} style={{ height }} role="img" aria-label={label}>
        {l && (
          <>
            <svg ref={svg} aria-hidden="true">
              <line x1={l.x0} x2={l.x0} y1={0} y2={height} />
              <line x1={l.xDue} x2={l.xDue} y1={0} y2={height} />
              <path style={{ strokeWidth: l.stroke }} /><circle r={phone ? 6 : 9} />
            </svg>
            {l.claims.map((c) => <span key={c.id} className={`replay2-words${c.weight === 500 ? ' tested' : ''}`} aria-hidden="true" style={{ fontSize: c.size, left: l.xWords }}>{c.text}</span>)}
          </>
        )}
      </div>
      {l && (
        <figcaption>
          <span style={phone ? { left: 0 } : { right: width - l.x0 + 8 }} className="before"><b>{day}</b>{then}</span>
          <span style={{ left: l.xDue + (phone ? 4 : 8) }}><b>{due}</b>{now}</span>
        </figcaption>
      )}
    </figure>
  )
}
