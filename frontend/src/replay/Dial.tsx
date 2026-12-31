import { useMemo } from 'react'
import { fullDay } from '../forecasts/days'
import { useWidth } from '../kit/big'
import { useViewport } from '../stage/hooks'
import { dayIndex, dialLayout, split } from './dialLayout'

/** Three years of closes to pick a day on. What came after the day is only faintly there. */
export function Dial({ days, closes, day, price, onPick }: { days: string[]; closes: number[]; day: string; price: (close: number) => string; onPick: (day: string) => void }) {
  const { phone } = useViewport()
  const [box, width] = useWidth<HTMLDivElement>()
  const height = phone ? 150 : 230
  const { points, years } = useMemo(() => dialLayout(days, closes, width, height), [days, closes, width, height])
  const at = dayIndex(days, day), on = Math.max(0, at)
  const [before, after] = useMemo(() => split(points, at), [points, at])
  if (!days.length) return null
  const [x, y] = points[on]
  return (
    <div className={closes.length ? 'replay2-dial' : 'replay2-dial bare'} ref={box} style={{ height: height + 28 }}>
      {width > 0 && (
        <>
          <svg aria-hidden="true" style={{ height }}>
            <path className="after" d={after} />
            {at >= 0 && <line x1={x} x2={x} y1={0} y2={height} />}
            <path d={before} />
            {at >= 0 && <><circle cx={x} cy={y} r={phone ? 8 : 11} /></>}
          </svg>
          {at >= 0 && closes.length > 0 && <span className="replay2-close" aria-hidden="true" style={x > width / 2 ? { right: width - x + 14, top: height - 28 } : { left: x + 14, top: height - 28 }}>{price(closes[on])}</span>}
          {years.map((r) => <span key={r.label} className="replay2-year" style={{ left: r.x }}>{r.label}</span>)}
        </>
      )}
      <input type="range" aria-label="Pick a day" min={0} max={days.length - 1} value={on} aria-valuetext={at < 0 ? `Before ${fullDay(days[0])}` : `${fullDay(days[on])}${closes.length ? `, ${price(closes[on])}` : ''}`} onChange={(e) => onPick(days[Number(e.target.value)])} />
    </div>
  )
}
