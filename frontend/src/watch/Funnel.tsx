import { useMemo } from 'react'
import { Link } from 'react-router-dom'
import { Move } from '../forecasts/Figures'
import { HORIZONS } from '../stage/forecast'
import type { Subject } from '../forecasts/subject'
import { money } from '../format'
import { useWidth } from '../kit/big'
import { svgPath } from '../stage/geometry'
import { useViewport } from '../stage/hooks'
import { funnelLayout, type Column } from './funnelLayout'
import { shareOfAll } from '../forecasts/howOften'

const AHEAD = { '1d': 'a day', '1w': 'a week', '1m': 'a month', '1y': 'a year' }

/** One asset's four forecasts, on the night side. `view` is the distance being looked at, or "all". */
export function Funnel({ subject: s, view, height, message }: { subject?: Subject; view: string; height: number; message?: string }) {
  const [ref, width] = useWidth<HTMLDivElement>()
  const { fonts } = useViewport()
  const plan = useMemo(() => (s && fonts && width && height > 200 ? funnelLayout(s, width, height, width < 480) : null), [s, fonts, width, height])
  const range = plan?.columns.some((c) => c.high || c.low), out = plan?.columns.some((c) => c.missing === 'run out'), bigger = s ? HORIZONS.filter((k) => s.outlooks[k]?.bigger) : []
  return (
    <div className="watch-funnel">
      {s && (
        <div className="watch-funnel-head">
          <p><b>{s.name}</b> {money(s.quote.price, s.quote.currency)} <span className="soft"><Move percent={s.change} /></span></p>
          {s.to && <Link className="txt" to={s.to}>Open {s.name}</Link>}
        </div>
      )}
      <div className="watch-drawing" ref={ref} style={{ height }}>
        {plan && s ? (
          <>
            <svg aria-hidden="true" width={width} height={height}>
              <path className="watch-fan" d={svgPath(plan.fan) + 'Z'} />
              <line x1={plan.dot} x2={width} y1={plan.y0} y2={plan.y0} />
              <path className="watch-past" d={svgPath(plan.past)} style={{ strokeWidth: plan.stroke }} />
              <circle cx={plan.dot} cy={plan.y0} r={plan.stroke * 1.9} />
            </svg>
            <ol className="plain-list" aria-label={`What we say about ${s.name}`}>
              {plan.columns.map((c) => <Ahead key={c.key} c={c} y0={plan.y0} small={plan.small} off={view !== 'all' && view !== c.key} />)}
            </ol>
          </>
        ) : message && <p className="watch-nothing">{message}</p>}
      </div>
      {plan && (
        <p className="watch-funnel-foot sm soft">
          {range ? `We expect ${shareOfAll(HORIZONS.flatMap((k) => (s?.outlooks[k]?.low != null ? [s.outlooks[k].often] : [])))} prices to land inside the pale shape. Distances are squeezed so a day and a year both fit.` : 'We have no price range to show for this one.'}
          {bigger.length > 0 && <> Expect a bigger move than usual {bigger.map((k) => `${AHEAD[k]} ahead`).join(' and ')}.</>}
          {out && ' Where it says run out, the day it was for has closed. Refresh for a new one.'}
        </p>
      )}
    </div>
  )
}

function Ahead({ c, y0, small, off }: { c: Column; y0: number; small: number; off: boolean }) {
  const place = { right: `calc(100% - ${c.right}px)`, width: c.width }
  return (
    <li className={off ? 'faded' : undefined}>
      <span className="watch-ahead" style={{ ...place, fontSize: small }}>{AHEAD[c.key]}<span className="vh"> ahead:</span></span>
      {c.high && <span className="watch-limit over" style={{ ...place, top: c.high.edge - 7 }}><i className={c.quiet ? 'vh' : undefined} style={{ fontSize: small }}>{c.high.words}</i> <b style={{ fontSize: c.size }}>{c.high.price}</b></span>}
      {c.low && <span className="watch-limit" style={{ ...place, top: c.low.edge + 7 }}><i className={c.quiet ? 'vh' : undefined} style={{ fontSize: small }}>{c.low.words}</i> <b style={{ fontSize: c.size }}>{c.low.price}</b></span>}
      {c.missing && <span className="watch-limit none" style={{ ...place, top: y0 + 8, fontSize: small }}>{c.missing}</span>}
    </li>
  )
}
