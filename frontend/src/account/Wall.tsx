import { useCallback, useEffect, useImperativeHandle, useLayoutEffect, useMemo, useRef, useState, type Ref } from 'react'
import { clamp, svgPath, type Box } from '../stage/geometry'
import { useViewport } from '../stage/hooks'
import { placeWords } from '../stage/words'
import { crossedBy, crosses, NARROW, upTo, wallLayout, WEIGHT, type WallLayout } from './wallLayout'

const ARRIVE = 900, ANSWER = 650, BACK = 350, CROSS = 400, HOLD = 100 // ms; signing in never waits longer than CROSS and HOLD
const LATEST = CROSS + HOLD + 80
const FIRST = 350 // ms before the first forecast goes

export interface WallHandle {
  /** Takes the line through the statement. It always settles, soon, whatever happens to the drawing. */
  cross(): Promise<void>
}
interface Props { statement: string; progress: number; ref?: Ref<WallHandle> } // progress: how much of the form is answered, 0 to 1
interface Moving { x: number; from: number; to: number; started: number; takes: number }

const still = () => matchMedia('(prefers-reduced-motion: reduce)').matches
const ease = (k: number) => (k < 0.5 ? 2 * k * k : 1 - (2 - 2 * k) ** 2 / 2)

/**
 * Forecasts, and under them a statement that is true until you make it false.
 * Each answer crosses out a forecast; only success crosses out the statement.
 */
export function Wall({ statement, progress, ref }: Props) {
  const { fonts, width: screen } = useViewport()
  const wall = useRef<HTMLDivElement>(null)
  const [size, setSize] = useState({ width: 0, height: 0 })
  const letters = useRef<Box[][]>([])
  const moving = useRef<Moving[]>([])
  const frame = useRef(0)
  const wanted = useRef({ progress, arrived: false, crossed: false })

  useLayoutEffect(() => {
    const measure = () => {
      if (!wall.current) return // the page has been left
      const { clientWidth: width, clientHeight: height } = wall.current
      setSize((was) => (was.width === width && was.height === height ? was : { width, height }))
    }
    measure()
    if (typeof ResizeObserver === 'undefined') return
    const watch = new ResizeObserver(measure)
    watch.observe(wall.current!)
    return () => watch.disconnect()
  }, [])
  const plan = useMemo<WallLayout | null>(() => {
    if (!fonts || !size.width || !size.height) return null
    const narrow = screen <= NARROW
    return wallLayout(statement, size.width, size.height, narrow ? 60 : 80, narrow)
  }, [fonts, size, statement, screen])

  const draw = useCallback((i: number, x: number) => {
    if (!plan) return
    const row = plan.rows[i], line = upTo(row.line, x), end = line[line.length - 1]
    const words = wall.current!.children[i] as HTMLElement
    const [path, dot] = wall.current!.querySelectorAll('g')[i].children
    path.setAttribute('d', svgPath(line))
    dot.setAttribute('transform', `translate(${end?.[0] ?? -99} ${end?.[1] ?? 0})`)
    words.style.setProperty('--gone', `${x - row.left}px`)
    words.classList.toggle('crossed', crosses(line, plan.stroke, letters.current[i]))
  }, [plan])

  /** Where each line should be by now. */
  const goals = useCallback(() => {
    if (!plan) return []
    const { progress: share, arrived, crossed } = wanted.current, forecasts = plan.rows.length - 1
    const gone = arrived ? crossedBy(share, forecasts) : 0
    return plan.rows.map((row, i) => ((i === forecasts ? crossed : i < gone) ? size.width + 40 : row.wait))
  }, [plan, size.width])

  const move = useCallback((takes: number) => {
    const now = performance.now()
    goals().forEach((to, i) => {
      const m = moving.current[i]
      if (m && m.to !== to) moving.current[i] = { x: m.x, from: m.x, to, started: now, takes: to < m.x ? BACK : takes }
    })
    cancelAnimationFrame(frame.current)
    const tick = (at: number) => {
      let more = false
      moving.current.forEach((m, i) => {
        if (m.x === m.to) return
        const k = still() ? 1 : clamp((at - m.started) / m.takes, 0, 1)
        m.x = k < 1 ? m.from + (m.to - m.from) * ease(k) : m.to
        if (k < 1) more = true
        draw(i, m.x)
      })
      if (more) frame.current = requestAnimationFrame(tick)
    }
    tick(now)
  }, [goals, draw])

  // Drawn afresh, at rest, whenever the wall changes size.
  useLayoutEffect(() => {
    if (!plan) return
    letters.current = plan.rows.map((row, i) => placeWords(wall.current!, wall.current!.children[i] as HTMLElement, { text: row.text, weight: WEIGHT, size: row.size }, row.baseline).letters)
    moving.current = goals().map((to) => ({ x: to, from: to, to, started: 0, takes: 0 }))
    moving.current.forEach((m, i) => draw(i, m.x))
    if (wanted.current.arrived) return
    const first = setTimeout(() => { wanted.current.arrived = true; move(ARRIVE) }, still() ? 0 : FIRST)
    return () => clearTimeout(first)
  }, [plan, goals, draw, move])

  useEffect(() => {
    if (wanted.current.crossed || wanted.current.progress === progress) return
    wanted.current.progress = progress
    if (progress) wanted.current.arrived = true
    move(ANSWER)
  }, [progress, move])
  useEffect(() => () => cancelAnimationFrame(frame.current), [])

  useImperativeHandle(ref, () => ({
    cross: () => {
      wanted.current.crossed = true
      return new Promise<void>((resolve) => {
        // Frames stop in a tab nobody is looking at, and signing in mustn't.
        const late = setTimeout(resolve, LATEST)
        try {
          move(CROSS)
          const box = wall.current!.children[(plan?.rows.length ?? 1) - 1]?.getBoundingClientRect()
          if (box && box.height > 0 && box.top >= -2 && box.bottom <= window.innerHeight + box.height / 3 && !still()) return
        } catch { /* the drawing is only a drawing */ }
        clearTimeout(late)
        resolve()
      })
    },
  }), [move, plan])

  return (
    <div className="forecast-wall" ref={wall} aria-hidden="true">
      {plan?.rows.map((r) => <span key={r.text} className="big-forecast" style={{ fontSize: r.size, left: r.left }}>{r.text}</span>)}
      {plan && <svg>{plan.rows.map((r) => <g key={r.text}><path style={{ strokeWidth: plan.stroke }} /><circle r={plan.dot} /></g>)}</svg>}
    </div>
  )
}
