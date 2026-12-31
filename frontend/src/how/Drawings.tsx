import { useEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode } from 'react'
import { BigWords } from '../kit/BigWords'
import { fitSize, useWidth } from '../kit/big'
import { svgPath } from '../stage/geometry'
import { useViewport } from '../stage/hooks'
import { capHeight } from '../stage/ink'
import { across, alike, edge, endingAt, fall, madeUp } from './madeUp'

/** Each step of the method, drawn with made-up prices. The text beside a drawing says the same, so it's hidden from screen readers. */
const Drawing = ({ children, note }: { children: ReactNode; note?: string }) => <figure className="method-drawing"><div aria-hidden="true">{children}</div>{note && <figcaption className="soft sm">{note}</figcaption>}</figure>

const LONG = madeUp(260, 1213)
const KEPT: [at: number, text: string, over: boolean][] = [[0.22, 'earnings', true], [0.5, 'the market around it', false], [0.76, 'news', true]]
export function Decades() {
  const [ref, width] = useWidth<HTMLDivElement>()
  const height = width < 560 ? 250 : 380, line = width ? across(LONG, width - 12, 40, height - 24) : []
  return (
    <Drawing note="Example. A made-up price, with some of what is kept beside it.">
      <div ref={ref} className="method-canvas" style={{ height }}>
        {width > 0 && (
          <>
            <svg><path d={svgPath(line)} /><circle cx={line[line.length - 1][0]} cy={line[line.length - 1][1]} r="9" /></svg>
            {KEPT.map(([at, text, over]) => {
              const [x, y] = line[Math.round(at * (line.length - 1))], clear = edge(line, x, text.length * 8 + 12, over)
              return <span key={text} className={over ? 'method-kept over' : 'method-kept'} style={over ? { left: x, top: clear - 30, height: y - clear + 24 } : { left: x, top: y + 6, height: clear - y + 24 }}>{text}</span>
            })}
          </>
        )}
      </div>
    </Drawing>
  )
}

const RUN = madeUp(150, 733, 0.25), STRETCH = 19, ALIKE = alike(RUN, STRETCH, 3)
const WEIGHTS: [string, number][] = [['trend', 1], ['momentum', 0.62], ['the market', 0.44], ['swings', 0.3], ['volume', 0.2]]
export function TwoModels() {
  const [ref, width] = useWidth<HTMLDivElement>()
  const height = width < 560 ? 200 : 250, line = width ? across(RUN, width, 44, height - 20) : []
  const box = (at: number) => ({ left: line[at][0], width: line[at + STRETCH - 1][0] - line[at][0] })
  return (
    <Drawing note="Example. The bigger the word, the more that input has mattered.">
      <p className="method-weights">{WEIGHTS.map(([w, k]) => <span key={w} style={{ '--k': k } as CSSProperties}>{w} </span>)}</p>
      <div ref={ref} className="method-canvas" style={{ height }}>
        {width > 0 && (
          <>
            {[...ALIKE, RUN.length - STRETCH].map((at, i) => <span key={at} className="method-alike" style={box(at)}>{i === ALIKE.length ? 'now' : 'alike'}</span>)}
            <svg><path d={svgPath(line)} /></svg>
          </>
        )}
      </div>
    </Drawing>
  )
}

const TRIES: [text: string, wrong: boolean][] = [['Not below $41', false], ['Not below $46', true], ['Not above $58', false], ['Not below $52', false], ['Not above $60', true]]
const HISTORY = madeUp(120, 907)
export function Tries() {
  const [ref, width] = useWidth<HTMLDivElement>()
  const phone = width < 560, size = phone ? 23 : 40, height = phone ? 56 : 84
  return (
    <Drawing note="Example. Each row is given a little more of the past, writes its forecast, then sees what came next. The app does this about 40 times.">
      <div ref={ref} className="method-tries">
        {width > 0 && TRIES.map(([text, wrong], i) => {
          const known = width * (phone ? 0.1 + i * 0.09 : 0.12 + i * 0.11), seen = HISTORY.slice(0, Math.round(30 + i * 21))
          const middle = height / 2, path = endingAt(seen, known, middle, middle - 6)
          return (
            <div key={text} style={{ height }}>
              <svg width={known} height={height}><path d={svgPath(path)} /><circle cx={known} cy={middle} r={phone ? 4 : 6} /></svg>
              <BigWords text={text} size={size} gone={wrong ? 1 : 0} seed={300 + i * 41} />
            </div>
          )
        })}
      </div>
    </Drawing>
  )
}

const SCORES: [name: string, right: number, says: string][] = [['Guessing', 52, 'The bar to beat'], ['One signal', 58, 'It shows'], ['Another signal', 51, 'No proven edge']]
export function Scores() {
  return (
    <Drawing note="Example. Made-up scores, one stroke for each of 100 forecasts.">
      <div className="method-scores">
        {SCORES.map(([name, right, says]) => (
          <div key={name}>
            <p><b>{right}</b><span>{name}<br /><span className="soft">{says}</span></span></p>
            <span className="method-strokes">{Array.from({ length: 100 }, (_, i) => <i key={i} className={i < right ? 'right' : undefined} />)}</span>
          </div>
        ))}
      </div>
    </Drawing>
  )
}

const DAYS = ['Written Monday', 'Scored Friday'], HIGH = 'Not above $110', LOW = 'Not below $95'
/** The week arrives when the drawing does, and can be run again. */
export function Scored() {
  const [ref, width] = useWidth<HTMLDivElement>()
  const { fonts } = useViewport()
  const [done, setDone] = useState(typeof IntersectionObserver === 'undefined')
  const again = useRef(0)
  useEffect(() => {
    if (typeof IntersectionObserver === 'undefined') return
    const watch = new IntersectionObserver(([e]) => { if (e.isIntersecting) { setDone(true); watch.disconnect() } }, { threshold: 0.6 })
    watch.observe(ref.current!)
    return () => { watch.disconnect(); clearTimeout(again.current) }
  }, [ref])
  const phone = width < 600, height = phone ? 300 : 460
  const plan = useMemo(() => {
    if (!width || !fonts) return null
    const size = fitSize([HIGH, LOW], width * (phone ? 0.84 : 0.6), 116)
    return { size, ...fall(width, height, size, size * capHeight(600)) }
  }, [width, fonts, phone, height])
  const run = () => {
    setDone(false)
    again.current = window.setTimeout(() => setDone(true), 350)
  }
  const last = plan?.line[plan.line.length - 1]
  return (
    <figure className="method-scored">
      <div ref={ref} aria-hidden="true" className={done ? 'method-week done' : 'method-week'} style={{ height, '--all': `${width}px` } as CSSProperties}>
        {plan && last && (
          <>
            <svg style={{ fontSize: plan.size }}><text x={plan.high.left} y={plan.high.baseline}>{HIGH}</text></svg>
            <svg className="method-ahead" style={{ fontSize: plan.size }}><text x={plan.low.left} y={plan.low.baseline}>{LOW}</text></svg>
            <svg className="method-past" style={{ fontSize: plan.size }}><text x={plan.low.left} y={plan.low.baseline}>{LOW}</text><path d={svgPath(plan.line)} /><circle cx={last[0]} cy={last[1]} r={phone ? 7 : 11} /></svg>
          </>
        )}
      </div>
      <figcaption>
        <span>{DAYS[0]}</span><span className="soft">Example. A made-up price. <button className="txt" onClick={run}>Run it again</button></span><span>{DAYS[1]}</span>
      </figcaption>
    </figure>
  )
}
