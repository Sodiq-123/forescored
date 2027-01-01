import { useCallback, useLayoutEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { money } from '../format'
import { clamp, touches, type Box } from '../stage/geometry'
import { useViewport } from '../stage/hooks'
import { pricing, type HorizonKey, type Outlook } from '../stage/forecast'
import { textWidth } from '../stage/ink'
import type { StageState } from '../stage/Stage'
import { useStage } from '../stage/useStage'
import { Chance, Move } from './Figures'
import { horizonLabel } from './days'
import { HorizonSwitch } from './HorizonSwitch'
import { rowColumns, rowHeight, rowLayout, type RowLayout } from './rowLayout'
import type { Subject } from './subject'
import './list.css'

export interface ListRow {
  subject: Subject
  moved?: string // the day of its last move, as in "Wed"
  waiting?: boolean // its figures are on their way
  message?: ReactNode // instead of the forecast: why there is none
}

interface Props {
  label: string
  rows: ListRow[]
  horizon: HorizonKey
  onHorizon: (h: HorizonKey) => void
  day: string // what to call a day ahead
  plain?: boolean // just the picture, without the columns of figures
}

const GAP = 24 // px between a column of figures and the next
const TRIANGLE = 14 // px, with the space after it
/** How far a move has to go to count as a big one. */
const bigMeans = (o?: Outlook) => { const over = o?.chance == null ? undefined : o.limit ?? o.usual; return over == null ? '–' : `over ${over.toFixed(1)}%` }
/** The chance of the way we call. Without a call nothing is said about direction: a chance beside every asset would read as one. */
const callChance = (o: Outlook) => (o.call === 'up' ? { chance: o.up, usual: o.usualUp } : { chance: 1 - o.up!, usual: 1 - o.usualUp! })
const priceOf = (s: Subject) => (s.quote.price > 0 ? money(s.quote.price, s.quote.currency) : '–')

/** The person's list: where each price has been, and what we say about where it goes. */
export function ForecastList({ label, rows, horizon, onHorizon, day, plain }: Props) {
  const view = useViewport()
  const example = rows.some((r) => r.subject.example)
  const calls = rows.some((r) => !r.message && r.subject.outlooks[horizon]?.call)
  // Prices come in any currency and size, so their column is as wide as the widest.
  const widest = (texts: string[], least: number) => (view.fonts ? Math.max(least, ...texts.map((t) => textWidth(t, 400, 0.002) * 16 + GAP)) : least)
  const price = widest(rows.map((r) => priceOf(r.subject)), 88), change = widest(rows.map((r) => `${r.subject.change.toFixed(1)}% ${r.moved ?? ''}`), 96) + TRIANGLE
  const root = useRef<HTMLDivElement>(null)
  const head = useRef<HTMLSpanElement>(null)
  const control = useRef<HTMLDivElement>(null)
  const [cell, setCell] = useState({ width: 0, left: 0, top: 0, switch: 0 })
  useLayoutEffect(() => {
    const box = head.current!.getBoundingClientRect(), origin = root.current!.getBoundingClientRect()
    setCell({ width: box.width, left: box.left - origin.left, top: control.current!.parentElement!.offsetHeight, switch: control.current!.offsetWidth })
  }, [view, calls, plain, example, price, change])

  const { past, xWords } = rowColumns(cell.width, view.phone, example)
  // On a wide screen the switch stands over the words it changes.
  const inline = view.width > 1180 && cell.width > 0 && xWords + cell.switch <= cell.width - 10
  const pastTitle = !view.phone && past + 104 <= xWords
  return (
    <div className={`forecasts${example ? ' example' : ''}${calls ? ' calls' : ''}${plain ? ' plain' : ''}`} ref={root} style={{ '--price': `${price}px`, '--change': `${change}px` } as CSSProperties}>
      <div className={inline ? 'horizon inline' : 'horizon'} style={inline ? { left: cell.left + xWords } : undefined}>
        <HorizonSwitch value={horizon} onChange={onHorizon} day={day} ref={control} />
      </div>
      <div role="table" aria-label={label}>
        <div className="forecast-head" role="row" style={inline ? { paddingTop: 16 } : undefined}>
          <span role="columnheader"><span className={example ? 'vh' : undefined}>{example ? 'Asset' : 'Your list'}</span></span>
          {!example && <span className="number price" role="columnheader">Price</span>}
          <span className="number change" role="columnheader">Last move</span>
          <span className="picture" role="columnheader" ref={head}>
            {pastTitle && <span style={{ left: past }}>{example ? 'Last closes' : 'Last 30 closes'}</span>}
            <span className={inline ? 'vh' : 'ahead'} style={{ left: xWords }}>{horizonLabel(horizon, day)}</span>
          </span>
          <span className="bigger" role="columnheader">Big move</span>
          {!example && <span className="big-means" role="columnheader">Big means</span>}
          {!example && <span className="number way" role="columnheader">Which way</span>}
        </div>
        {rows.map((r) => <Row key={r.subject.id} {...r} horizon={horizon} width={view.fonts ? cell.width : 0} phone={view.phone} />)}
      </div>
    </div>
  )
}

const Bone = ({ width }: { width: number }) => <span className="bone" style={{ width }} />

function Row({ subject: s, moved, waiting, message, horizon, width, phone }: ListRow & { horizon: HorizonKey; width: number; phone: boolean }) {
  const o = message || waiting ? undefined : s.outlooks[horizon]
  const height = rowHeight(phone)
  const cells = s.example ? (
    <>
      <span className="number change" role="cell"><span className={s.change < 0 ? 'tri down' : 'tri'} aria-hidden="true" />{s.change < 0 ? 'Down' : 'Up'}</span>
      <Picture subject={s} horizon={horizon} width={width} phone={phone} />
      <span className={o?.bigger ? 'bigger strong' : 'bigger soft'} role="cell">{o?.chance == null ? 'We don’t say' : o.bigger ? 'Likelier than usual' : 'About as usual'}</span>
    </>
  ) : (
    <>
      <span className="number price" role="cell">{waiting ? <Bone width={56} /> : priceOf(s)}</span>
      <span className="number change" role="cell">{waiting ? <Bone width={48} /> : s.quote.price > 0 ? <><Move percent={s.change} /> <span className="soft">{moved}</span></> : null}</span>
      <Picture subject={s} horizon={horizon} width={waiting ? 0 : width} phone={phone} message={message} />
      <span className={o?.bigger ? 'bigger strong' : 'bigger soft'} role="cell">{waiting ? <Bone width={72} /> : <Chance chance={o?.chance} usual={o?.usualChance} />}</span>
      <span className="big-means soft" role="cell">{waiting ? <Bone width={56} /> : bigMeans(o)}</span>
      <span className="number way strong" role="cell">{o?.call && <><span className={o.call === 'down' ? 'tri down' : 'tri'} aria-hidden="true" />{o.call === 'up' ? 'Up' : 'Down'} <Chance {...callChance(o)} /></>}</span>
    </>
  )
  return (
    <div className={message ? 'forecast-row noted' : 'forecast-row'} role="row" style={{ height, '--middle': `${height / 2}px` } as CSSProperties} aria-busy={waiting || undefined}>
      {s.to ? <Link className="name" role="rowheader" to={`${s.to}?h=${horizon}`} title={s.name}><span>{s.name}</span></Link> : <span className="name" role="rowheader">{s.name || <Bone width={72} />}</span>}
      {cells}
    </div>
  )
}

/** One asset's line and words. */
function Picture({ subject, horizon, width, phone, message }: { subject: Subject; horizon: HorizonKey; width: number; phone: boolean; message?: ReactNode }) {
  const tag = useRef<HTMLSpanElement>(null)
  const written = !message
  const drawable = width > 0 && (subject.past.length > 1 || !!subject.outlooks[horizon])
  const layout = useMemo(() => (drawable ? rowLayout(subject, horizon, width, phone, written) : null), [subject, horizon, width, phone, written, drawable])

  const build = useCallback(() => {
    if (!layout) return null
    const o = subject.outlooks[horizon]
    const words = o && !subject.example ? pricing(subject.quote, o) : null
    const calm = layout.claims.find((c) => c.side === 'calm')?.at
    return {
      ...layout,
      label: `Try a price for ${subject.name}`,
      snap: words?.snap,
      describe: ({ trial, crossed }: StageState) => {
        if (!trial) return words ? `${money(subject.quote.price, subject.quote.currency)}, today’s price` : 'Today’s price'
        const verdict = crossed.length ? `Crosses out: ${layout.claims.filter((c) => crossed.includes(c.id)).map((c) => c.text).join(', ')}` : 'Everything stands'
        return words ? `${words.tried(trial.value)}, ${trial.value < 0 ? 'down' : 'up'} ${Math.abs(trial.value).toFixed(1)}%. ${verdict}` : verdict
      },
      onChange: words ? (state: StageState) => showTried(tag.current!, state, words.tried, calm, layout, { width, phone }) : undefined,
    }
  }, [layout, subject, horizon, width, phone])
  const { el } = useStage(build)

  return (
    <div className="picture" role="cell">
      <div className="drawing" ref={el} />
      <span className="tried" ref={tag} aria-hidden="true" />
      {message ? <span className="note" style={{ left: rowColumns(width, phone).xWords, top: '50%', transform: 'translateY(-50%)' }}>{message}</span>
        : layout?.claims.length === 0 && <span className="note soft" style={{ left: layout.xWords, top: layout.y0 - 12 }}>nothing written</span>}
    </div>
  )
}

/** Writes "If $168" beside the price being tried. The real price and move stay where they are. */
function showTried(tag: HTMLElement, { trial, at, line, words }: StageState, price: (percent: number) => string, calm: number | undefined, layout: RowLayout, { width, phone }: { width: number; phone: boolean }) {
  tag.style.visibility = 'hidden'
  if (!trial) return
  const height = rowHeight(phone)
  const p = price(trial.value)
  const write = (split: boolean, move?: number) => {
    tag.replaceChildren(`If ${split ? '' : p}`)
    if (split) tag.append(document.createElement('br'), p)
    if (move != null) {
      const size = Math.abs(move)
      // One more decimal where one would read the same as the calm limit.
      const text = size.toFixed(calm != null && size.toFixed(1) === calm.toFixed(1) ? 2 : 1)
      tag.append(document.createElement('br'), Object.assign(document.createElement('i'), { className: Number(text) ? (move < 0 ? 'tri down' : 'tri') : '' }), `${text}%`)
    }
  }
  const place = (x: number, y: number) => {
    tag.style.transform = `translate(${x}px,${y.toFixed(1)}px)`
    tag.style.visibility = ''
  }
  if (!phone) {
    write(width < 400, width < 400 ? undefined : trial.value)
    return place(layout.xEnd + 18, clamp(at[1] - 18, 4, height - 41))
  }
  // On a phone it goes wherever the words, the line and the chance beside them leave room.
  const middle = height / 2
  const free = (box: Box) =>
    !words.some((w) => box.left < w.right + 4 && box.top < w.bottom + 2 && box.bottom > w.top - 2) && !touches(line, 8, box) && (box.bottom <= middle - 9 || box.top >= middle + 9)
  for (const [split, y] of [[false, 4], [false, height - 20], [true, middle - 46], [true, middle + 15], [false, middle - 30], [false, middle + 14]] as const) {
    write(split)
    const w = tag.offsetWidth, x = width + 40 - w
    if (free({ left: x, right: x + w, top: y, bottom: y + (split ? 30 : 15) })) return place(x, y)
  }
}
