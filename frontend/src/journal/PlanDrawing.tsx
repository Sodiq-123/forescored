import { useMemo } from 'react'
import { svgPath } from '../stage/geometry'
import { useViewport } from '../stage/hooks'
import { roundPrice, tradePrice } from './figures'
import { planLayout, type Plan } from './planLayout'
import { useBox } from './useBox'
import './plan.css'

const stopText = (p: Plan) => (p.stop ? `Not below ${roundPrice(p.stop)}` : 'Not below what?')
const targetText = (p: Plan) => (p.target ? `Enough at ${roundPrice(p.target)}` : 'Enough at what?')

/** The words a trade was made on, at their prices, and what the price did to them. `unpriced`: its price isn't known yet. */
export function PlanDrawing({ plan, startNote, endNote, unpriced }: { plan: Plan; startNote: string; endNote?: string; unpriced?: boolean }) {
  const [ref, box] = useBox<HTMLDivElement>()
  const { fonts, phone } = useViewport()
  const narrow = phone || box.width < 520
  const l = useMemo(() => (fonts && box.width > 200 && box.height ? planLayout(plan, { stop: stopText(plan), target: targetText(plan) }, box.width, box.height, narrow) : null), [plan, box, narrow, fonts])
  const said = [
    unpriced ? 'Your plan will be drawn here.' : `${plan.end == null ? 'Buying' : 'Bought'} at ${tradePrice(plan.entry)}.`,
    plan.end != null && `${endNote} ${tradePrice(plan.end)}.`,
    ...(l?.words ?? []).filter((w) => !w.ghost).map((w) => `${w.text}${w.crossed ? ', crossed out' : ''}.`),
  ].filter(Boolean).join(' ')
  const falls = !!l?.end && l.end[1] > l.start[1]
  return (
    <div className="plan-drawing" ref={ref} role="img" aria-label={said}>
      {l && (
        <svg aria-hidden="true">
          {l.words.map((w) => <text key={w.id} className={`plan-words${w.crossed ? ' crossed' : ''}${w.ghost ? ' ghost' : ''}`} x={w.x} y={w.baseline} style={{ fontSize: w.size }}>{w.text}</text>)}
          {l.past.length > 1 && <path className="plan-price" d={svgPath(l.past)} strokeWidth={l.stroke} />}
          {l.end && <path className="plan-price" d={svgPath(l.line)} strokeWidth={l.stroke} />}
          {l.end && <circle className="plan-start" cx={l.start[0]} cy={l.start[1]} r={l.dot - 2} strokeWidth={3} />}
          <circle className="plan-dot" cx={(l.end ?? l.start)[0]} cy={(l.end ?? l.start)[1]} r={l.dot} />
          {/* Beside the start, on the side the price didn't take. */}
          {l.end ? (
            <text x={l.start[0] - l.dot} y={l.start[1] + (falls ? -22 : 30)}><tspan className="plan-strong">{tradePrice(plan.entry)}</tspan>{narrow ? '' : ` ${startNote}`}</text>
          ) : (
            <text x={l.start[0] + l.dot + 10} y={l.start[1] + 5}>{!unpriced && <tspan className="plan-strong">{tradePrice(plan.entry)} </tspan>}{startNote}</text>
          )}
          {l.end && !narrow && <text x={l.end[0] + 22} y={l.end[1] - 3}><tspan className="plan-strong">{tradePrice(plan.end)}</tspan><tspan x={l.end[0] + 22} dy="19">{endNote}</tspan></text>}
        </svg>
      )}
    </div>
  )
}
