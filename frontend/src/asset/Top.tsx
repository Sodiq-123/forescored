import { useRef, useState, type ReactNode } from 'react'
import type { Report } from '../api'
import { dayAhead, dayMonth, fullDay, localDate, pastDay, pastDayShort } from '../forecasts/days'
import { Move } from '../forecasts/Figures'
import type { Sentence } from '../forecasts/headline'
import { HorizonSwitch } from '../forecasts/HorizonSwitch'
import { tradesEveryDay, type Subject } from '../forecasts/subject'
import { ago, money } from '../format'
import { useViewport } from '../stage/hooks'
import type { HorizonKey } from '../stage/forecast'
import { BigMove } from './BigMove'
import { Field, type FieldHandle, type Tried } from './Field'
import { reading, short } from './sentences'

const RUN_OUT: Sentence[] = [{ text: 'This forecast has run out.' }]

interface Props {
  report: Report
  subject: Subject
  horizon: HorizonKey
  onHorizon: (h: HorizonKey) => void
  onTry: (t: Tried | null) => void
  tried: Tried | null
  earlier?: ReactNode // which analysis this is
  actions: ReactNode
  onFresh: () => void // makes a new forecast
  running: boolean
  notice?: ReactNode // earnings, or an analysis that failed
}

/** The top of an asset's page: its price, what we say about it, and the price to pull. */
export function Top({ report, subject, horizon, onHorizon, onTry, tried, earlier, actions, onFresh, running, notice }: Props) {
  const [now] = useState(() => new Date())
  const { phone } = useViewport()
  const forecast = report.horizons.find((x) => x.key === horizon)
  const field = useRef<FieldHandle>(null)
  const day = dayAhead([subject.target], now)
  // Made after that day closed, and still for it: the new prices hadn't come in.
  const stale = !!forecast?.endsAt && report.generatedAt >= forecast.endsAt
  const everyDay = tradesEveryDay(report.class)
  const ranOut = subject.ranOut?.[horizon]
  const moved = everyDay && report.asOf === localDate(now) ? (phone ? 'today' : 'so far today') : phone ? pastDayShort(report.asOf, now) : pastDay(report.asOf, now)
  return (
    <div className="sky asset-top">
      <div className="wrap">
        <header className="asset-title">
          <h1>{subject.name}</h1>
          <span className="asset-price">{money(report.price, report.currency)}</span>
          <span className="asset-price soft"><Move percent={subject.change} /> {moved}</span>
          <span className="soft sm asset-when">{report.symbol}{report.exchange && `, ${report.exchange}`}. Analysed {ago(report.generatedAt)}{earlier && <>. {earlier}</>}</span>
        </header>
        <p className="asset-says" role={ranOut != null ? 'status' : undefined}>{(ranOut != null ? RUN_OUT : short(subject, horizon, day)).map((s, i) => <span key={i} className={s.soft ? 'soft' : undefined}>{i > 0 && ' '}{s.text}</span>)}</p>
        <BigMove outlook={subject.outlooks[horizon]} size={subject.sizes[horizon]} />
        {ranOut != null && (
          <p className="asset-notice">
            {ranOut && `It was for ${(horizon === '1y' ? fullDay : dayMonth)(ranOut)}. `}
            {stale && 'There were no newer prices when we last looked. '}
            <button className="txt" disabled={running} onClick={onFresh}>{running ? 'Working on a new one…' : 'Get a new one'}</button>
          </p>
        )}
        {notice}
        <div className="asset-controls">
          <HorizonSwitch value={horizon} onChange={onHorizon} day={day.label} />
          <div className="asset-actions">{actions}</div>
        </div>
        <Field ref={field} subject={subject} dates={report.chart.dates} closes={report.chart.close} horizon={horizon} onTry={onTry} />
        <div className="asset-reading">
          <p aria-live="polite">{reading(subject, horizon, tried, ranOut != null ? 'The day it was for is over, so there’s nothing here to go by.' : forecast?.available === false ? forecast.reason : undefined)}</p>
          {tried && <button className="txt" onClick={() => field.current?.putBack()}>Put it back</button>}
        </div>
      </div>
    </div>
  )
}
