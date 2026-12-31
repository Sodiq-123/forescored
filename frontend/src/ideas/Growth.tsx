import { useWidth } from '../kit/big'
import { fmtDate } from '../format'

const TOP = 16, BOTTOM = 32, APART = 24
const times = (v: number) => `${v >= 10 ? v.toFixed(0) : v.toFixed(1)}×`

/** What 1 grew into, for a basket and for everything it was picked from. Not a price, so it's drawn in ink. */
export function Growth({ picked, all, dates, names }: { picked: number[]; all: number[]; dates: string[]; names: [string, string] }) {
  const [ref, width] = useWidth<HTMLDivElement>()
  if (picked.length < 2 || all.length < 2) return <p className="soft">Not enough periods to draw yet.</p>
  const phone = width < 600, height = phone ? 260 : 360, right = phone ? 0 : 190
  const logs = [...picked, ...all].filter((v) => v > 0).map(Math.log), lo = Math.min(0, ...logs), hi = Math.max(...logs)
  const y = (v: number) => TOP + ((hi - Math.log(Math.max(v, 1e-9))) / (hi - lo || 1)) * (height - TOP - BOTTOM)
  const path = (vs: number[]) => vs.map((v, i) => `${i ? 'L' : 'M'}${((i / (vs.length - 1)) * (width - right)).toFixed(1)} ${y(v).toFixed(1)}`).join('')
  const ends = [picked[picked.length - 1], all[all.length - 1]], at = ends.map(y)
  if (Math.abs(at[0] - at[1]) < APART) { // the two labels would touch
    const middle = (at[0] + at[1]) / 2, up = at[0] <= at[1] ? 0 : 1
    at[up] = middle - APART / 2
    at[1 - up] = middle + APART / 2
  }
  const day = (d?: string) => (d ? fmtDate(d.slice(0, 10), { month: 'short', year: 'numeric' }) : '')
  return (
    <figure className="ideas-growth" ref={ref}>
      {phone && <figcaption>{names.map((n, i) => <span key={n} className={i ? 'soft' : ''}><i className={i ? 'dashed' : ''} />{n} {times(ends[i])}</span>)}</figcaption>}
      <div style={{ height }}>
        {width > 0 && (
          <svg width={width} height={height} role="img" aria-label={`From ${day(dates[0])} to ${day(dates[dates.length - 1])}, 1 grew into ${ends[0].toFixed(2)} for ${names[0].toLowerCase()} and ${ends[1].toFixed(2)} for ${names[1].toLowerCase()}.`}>
            <path className="base" d={`M0 ${y(1)}H${width - right}`} />
            <path className="dashed" d={path(all)} /><path d={path(picked)} />
          </svg>
        )}
        {!phone && names.map((n, i) => <span key={n} className={i ? 'ideas-end soft' : 'ideas-end'} style={{ top: at[i] - 12, left: width - right + 14 }}><b>{times(ends[i])}</b> {n}</span>)}
        <span className="ideas-date sm soft" style={{ left: 0 }}>{day(dates[0])}</span>
        <span className="ideas-date sm soft" style={{ right }}>{day(dates[dates.length - 1])}</span>
      </div>
    </figure>
  )
}
