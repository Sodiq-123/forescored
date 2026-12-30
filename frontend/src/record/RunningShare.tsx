import { useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent, type PointerEvent } from 'react'
import { dayMonth, shortDay } from '../forecasts/days'
import { clamp, svgPath, touches, type Box, type Point } from '../stage/geometry'
import { useViewport } from '../stage/hooks'
import { textWidth } from '../stage/ink'
import { painted } from '../stage/path'
import { placeWords } from '../stage/words'
import { share, type Standing } from './marked'
import { runningLayout, runningLine } from './runningLayout'

const NARROW = 900
const HANDLE = 24 // half the dot's touch target, px

interface Props { days: Standing[]; text: string }

/** The share right so far, drawn as the line that can cross out our own claim. */
export function RunningShare({ days, text }: Props) {
  const { width: screen, fonts } = useViewport()
  const field = useRef<HTMLDivElement>(null)
  const words = useRef<HTMLSpanElement>(null)
  const handle = useRef<HTMLDivElement>(null)
  const grab = useRef<number | null>(null) // while dragging: from the pointer to the dot's middle
  const [width, setWidth] = useState(0)
  const [letters, setLetters] = useState<Box[]>([])
  const last = days.length - 1
  const [at, setAt] = useState(last)
  const [x, setX] = useState<number>() // px, between two days

  useLayoutEffect(() => setWidth(field.current!.clientWidth), [screen])
  const narrow = screen <= NARROW
  const layout = useMemo(() => (width && fonts ? runningLayout(days, text, width, narrow) : null), [days, text, width, narrow, fonts])

  // The words start where the line first comes down to them, or as near as they fit.
  useLayoutEffect(() => {
    const el = words.current
    if (!layout || !el) return
    const room = layout.xEnd - el.offsetWidth - 14
    const start = clamp(layout.first < 0 ? room : layout.xs[layout.first] - 2, 0, room)
    const place = (left: number) => {
      el.style.left = `${left}px`
      return placeWords(field.current!, el, { text, weight: 500, size: layout.size }, layout.baseline).letters
    }
    let found = place(start)
    if (layout.first >= 0) {
      const line = painted(runningLine(layout, days, layout.first))
      const crossed = () => found.some((l) => touches(line, layout.stroke, l))
      // That day must end on a letter, not in the gap between two.
      for (let shift = 2; !crossed() && shift < 80; shift += 2) found = place(Math.max(0, start - shift))
    }
    setLetters(found)
  }, [layout, days, text])

  const day = days[at], value = share(day)
  const line = layout ? painted(runningLine(layout, days, at, x)) : []
  const end: Point = line[line.length - 1] ?? [0, 0]
  const crossed = !!layout && letters.some((l) => touches(line, layout.stroke, l))
  const reading = `By ${dayMonth(day.date)}: ${day.marked.toLocaleString()} marked, ${day.right.toLocaleString()} right. ${verdict(value, crossed, at === last, days.some((d) => share(d) > 50))}`

  const go = (i: number) => {
    setAt(clamp(i, 0, last))
    setX(undefined)
  }
  const pull = (clientX: number) => {
    const to = clamp(clientX - field.current!.getBoundingClientRect().left, 0, layout!.xEnd)
    setAt(Math.max(0, layout!.xs.findLastIndex((px) => px <= to + 0.5)))
    setX(to)
  }
  const down = (e: PointerEvent<HTMLDivElement>) => {
    const byDot = handle.current!.contains(e.target as Node)
    // Away from the dot a touch scrolls the page; a tap is handled by the click.
    if (e.button || !layout || (!byDot && e.pointerType !== 'mouse')) return
    grab.current = byDot ? handle.current!.getBoundingClientRect().left + HANDLE - e.clientX : 0
    e.currentTarget.setPointerCapture(e.pointerId)
    if (e.pointerType === 'mouse') {
      e.preventDefault()
      handle.current!.focus({ preventScroll: true })
    }
    if (!byDot) pull(e.clientX)
  }
  const stop = () => {
    grab.current = null
    setX(undefined)
  }
  const tap = (e: React.MouseEvent) => {
    if ((e.nativeEvent as globalThis.PointerEvent).pointerType === 'mouse' || !layout || handle.current!.contains(e.target as Node)) return
    pull(e.clientX)
    setX(undefined)
  }
  const key = (e: KeyboardEvent) => {
    const to = { ArrowLeft: at - 1, ArrowDown: at - 1, ArrowRight: at + 1, ArrowUp: at + 1, PageDown: at - 7, PageUp: at + 7, Home: 0, End: last, Escape: last }[e.key]
    if (to === undefined) return
    e.preventDefault()
    go(to)
  }

  const label = `${value.toFixed(1)}% `, date = shortDay(day.date)
  const labelWidth = layout ? 14 * (textWidth(label, 500) + textWidth(date, 400)) : 0
  const underWords = !!layout && (crossed || value <= 50)
  return (
    <>
      <div className="stage running" ref={field} style={{ height: layout?.height ?? 300 }} onPointerDown={down} onPointerMove={(e) => { if (grab.current !== null) pull(e.clientX + grab.current) }} onPointerUp={stop} onPointerCancel={stop} onClick={tap}>
        <span className={crossed ? 'stage-words tested crossed' : 'stage-words tested'} ref={words} style={{ fontSize: layout?.size }}>{text}</span>
        <svg aria-hidden="true">
          {layout && !narrow && letters.length > 0 && <path className="coin-toss" d={`M0 ${layout.middle}H${Math.max(0, Math.min(...letters.map((l) => l.left)) - 12)}`} />}
          <path d={svgPath(line)} style={{ strokeWidth: layout?.stroke }} />
        </svg>
        {layout && !narrow && <span className="stage-label soft" style={{ top: layout.middle + 6 }}>50%, a coin toss</span>}
        {layout && (
          <span className="stage-label soft" style={{ transform: `translate(${clamp(end[0] - labelWidth / 2, 0, width - labelWidth)}px,${underWords ? layout.height - (narrow ? 26 : 32) : end[1] - 44}px)` }}>
            <b>{label}</b>{date}
          </span>
        )}
        <div className="stage-dot" ref={handle} tabIndex={0} role="slider" aria-label="Go back in time" aria-valuemin={0} aria-valuemax={last} aria-valuenow={at} aria-valuetext={`${dayMonth(day.date)}, ${value.toFixed(1)}% right`} style={{ transform: `translate(${end[0]}px,${end[1]}px)` }} onKeyDown={key}><i /></div>
      </div>
      <p className="running-reading" aria-live="polite">{reading}</p>
    </>
  )
}

function verdict(value: number, crossed: boolean, now: boolean, everAhead: boolean): string {
  if (value > 50) {
    if (crossed) return now ? 'It fell to a coin toss or worse for a while, so the words stay crossed out.' : 'Ahead of a coin toss again, after falling to it.'
    return now ? 'Pull the line back to see how it got here.' : 'It still looked better than a coin toss.'
  }
  if (now) return everAhead ? 'Pull the line back to see when it stopped looking good.' : 'It hasn’t been ahead of a coin toss on any day.'
  return value === 50 ? 'No better than a coin toss.' : 'Worse than a coin toss.'
}
