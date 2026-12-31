import { useMemo, useRef, type KeyboardEvent, type PointerEvent } from 'react'
import { useBox } from '../journal/useBox'
import { svgPath } from '../stage/geometry'
import { useViewport } from '../stage/hooks'
import { partOf, roundLayout, type RoundPlan, type RoundPrices, type RoundWords } from './roundLayout'

interface Props {
  prices: RoundPrices
  plan: RoundPlan
  stops: number[]
  targets: number[]
  share?: number // how much of the month has been shown, 0 to 1
  onPlan?: (p: RoundPlan) => void // lets the words be dragged
  small?: boolean
  label: string
}

/** Six months of prices, and the month after with the plan written on it. */
export function RoundDrawing({ prices, plan, stops, targets, share = 1, onPlan, small, label }: Props) {
  const [ref, box] = useBox<HTMLDivElement>()
  const { fonts, phone } = useViewport()
  const l = useMemo(() => (fonts && box.width > 100 && box.height ? roundLayout(prices, plan, { ...box, stops, targets, small, narrow: phone }) : null), [fonts, box, prices, plan, stops, targets, small, phone])
  const dragging = useRef<RoundWords['id'] | null>(null)

  const change = (id: RoundWords['id'], value: number) => { if (value !== plan[id]) onPlan?.({ ...plan, [id]: value }) }
  const drag = (e: PointerEvent) => {
    if (dragging.current && l) change(dragging.current, l.nearest(dragging.current, e.clientY - ref.current!.getBoundingClientRect().top))
  }
  const key = (id: RoundWords['id'], e: KeyboardEvent) => {
    const options = id === 'stop' ? stops : targets, at = options.indexOf(plan[id])
    const by = { ArrowUp: id === 'stop' ? -1 : 1, ArrowDown: id === 'stop' ? 1 : -1, ArrowRight: 1, ArrowLeft: -1 }[e.key]
    if (!by) return
    e.preventDefault()
    change(id, options[Math.max(0, Math.min(options.length - 1, at + by))])
  }

  const month = l && partOf(l.month, share), end = month?.[month.length - 1]
  const done = share >= 1
  return (
    <div className={`practice-drawing plan-drawing${small ? ' small' : ''}`} ref={ref} role={onPlan ? 'group' : 'img'} aria-label={label}>
      {l && (
        <svg aria-hidden={onPlan ? undefined : true}>
          <rect className="practice-hidden" x={l.day[0]} y={0} width={Math.max(0, box.width - l.day[0])} height={box.height} />
          {l.words.map((w) => {
            const text = <text className={`plan-words${done && w.crossed ? ' crossed' : ''}`} x={w.x} y={w.baseline} style={{ fontSize: w.size }}>{w.text}</text>
            if (!onPlan) return <g key={w.id}>{text}</g>
            const options = w.id === 'stop' ? stops : targets
            return (
              <g key={w.id} className="practice-handle" role="slider" tabIndex={0} aria-label={w.id === 'stop' ? 'Stop: sell if it falls this far' : 'Target: sell if it rises this far'} aria-orientation="vertical"
                aria-valuemin={options[0] * 100} aria-valuemax={options[options.length - 1] * 100} aria-valuenow={Math.round(plan[w.id] * 100)} aria-valuetext={w.text}
                onKeyDown={(e) => key(w.id, e)}
                onPointerDown={(e) => { dragging.current = w.id; e.currentTarget.setPointerCapture(e.pointerId) }}
                onPointerMove={drag} onPointerUp={() => { dragging.current = null }} onPointerCancel={() => { dragging.current = null }}>
                <rect x={w.x - 6} y={w.baseline - w.size * 0.9} width={w.width + 12} height={w.size * 1.25} rx={4} />
                {text}
              </g>
            )
          })}
          <path className="plan-price" d={svgPath(l.past)} strokeWidth={l.stroke} />
          {done && l.rest.length > 1 && <path className="practice-rest" d={svgPath(l.rest)} />}
          {month && month.length > 1 && <path className="plan-price" d={svgPath(month)} strokeWidth={l.stroke} />}
          {!small && end && <circle className="plan-start" cx={l.day[0]} cy={l.day[1]} r={l.dot - 2} strokeWidth={3} />}
          <circle className="plan-dot" cx={(end ?? l.day)[0]} cy={(end ?? l.day)[1]} r={l.dot} />
          {!small && <text x={l.day[0] - 12} y={box.height - 14} textAnchor="end">{phone ? 'Six months before' : 'Six months up to the day'}</text>}
          {!small && <text x={l.day[0] + 14} y={box.height - 14}>{prices.after ? 'The month after' : 'The month after, hidden'}</text>}
        </svg>
      )}
    </div>
  )
}
