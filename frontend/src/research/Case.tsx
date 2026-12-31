import type { CSSProperties } from 'react'
import type { ResearchFinding, ResearchReport } from '../api'
import { shortDate as day } from '../format'
import { useWidth } from '../kit/big'
import { svgPath } from '../stage/geometry'
import { Cites } from './Findings'
import { priceBand, under, type Close, type Label } from './priceBand'
import { Since } from './Since'
import { money, type Sources } from './text'

interface Props { r: ResearchReport; src: Sources; now?: number; at?: string; closes: Close[] }

/** The case for on the day side, the case against on the night side, and the price since as the edge between them. */
export function Case({ r, src, now, at, closes }: Props) {
  return (
    <section className="paper-case" aria-label="The case for and against">
      <div className="wrap"><Side title="For" lead="The best honest argument for it" list={r.bullCase} src={src} /></div>
      {now && r.price ? <Band r={r} now={now} at={at} closes={closes} /> : null}
      <div className="night">
        <div className="wrap">
          <Side title="Against" lead="The best honest argument against it" list={r.bearCase} src={src} />
          {(!now || !r.price) && <p className="paper-edge-note soft">{r.price ? `The price when this was written was ${money(r.price, r.kind)}. We have no current price.` : 'We have no price for this one.'}</p>}
        </div>
      </div>
    </section>
  )
}

function Side({ title, lead, list, src }: { title: string; lead: string; list: ResearchFinding[] | null; src: Sources }) {
  return (
    <div className="paper-side">
      <div className="paper-side-title"><h2><span className="vh">The case </span>{title}</h2><p className="soft">{lead}</p></div>
      {list?.length
        ? <ul className="plain-list">{list.map((f, i) => <li key={i}>{f.text}<Cites ids={f.sources} src={src} /></li>)}</ul>
        : <p className="paper-none soft">It found nothing to put here.</p>}
    </div>
  )
}

function Band({ r, now, at, closes }: { r: ResearchReport; now: number; at?: string; closes: Close[] }) {
  const [ref, width] = useWidth<HTMLDivElement>()
  const phone = width <= 760, height = phone ? 260 : 340
  const margin = phone ? 16 : Math.max(width <= 1180 ? 32 : 48, (width - 1360) / 2 + 48)
  const b = width ? priceBand(r.price, now, closes, r.createdAt, at ? Date.parse(at) : 0, width, height, margin) : null
  const label = (l: Label, end: boolean): CSSProperties => ({ top: l.top, ...(end ? { right: width - l.x } : { left: l.x }) })
  const move = Math.abs(now / r.price - 1) < 0.0005 ? 'no change' : <Since from={r.price} to={now} />
  return (
    <figure className="paper-band">
      <div ref={ref} style={{ height }}>
        {b && (
          <>
            <svg aria-hidden="true" width={width} height={height}>
              <path className="paper-dark" d={under(b.line, width, height)} />
              <path className="paper-price" d={svgPath(b.line)} />
              {[b.line[0], b.line[b.line.length - 1]].map(([x, y], i) => <circle key={i} cx={x} cy={y} r={phone ? 7 : 10} />)}
            </svg>
            <p className={b.from.above ? 'paper-at' : 'paper-at on-night'} style={label(b.from, false)}><b>{money(r.price, r.kind)}</b>{day(r.createdAt)}, when written</p>
            <p className={b.to.above ? 'paper-at end' : 'paper-at end on-night'} style={label(b.to, true)}><b>{money(now, r.kind)}</b>{at ? `${day(at)}, ` : 'now, '}{move}</p>
          </>
        )}
      </div>
      <figcaption className="night">
        <div className="wrap soft">
          {closes.length ? 'The price since this report was written, day by day.' : 'A straight line between the two prices we know: the day this was written, and the latest.'} It doesn’t settle the case either way.
        </div>
      </figcaption>
    </figure>
  )
}
