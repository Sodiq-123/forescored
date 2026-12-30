import { useRef, useState, type ReactNode } from 'react'
import type { Report } from '../api'
import { dayAhead, localDate, pastDay, pastDayShort } from '../forecasts/days'
import { Move } from '../forecasts/Figures'
import { HorizonSwitch } from '../forecasts/HorizonSwitch'
import { expired, tradesEveryDay, type Subject } from '../forecasts/subject'
import { ago, money } from '../format'
import { useViewport } from '../stage/hooks'
import type { HorizonKey } from '../stage/forecast'
import { Field, type FieldHandle, type Tried } from './Field'
import { reading, short } from './sentences'

interface Props {
  report: Report
  subject: Subject
  horizon: HorizonKey
  onHorizon: (h: HorizonKey) => void
  onTry: (t: Tried | null) => void
  tried: Tried | null
  earlier?: ReactNode // which analysis this is
  actions: ReactNode
  notice?: ReactNode // earnings, or an analysis that failed
}

/** The top of an asset's page: its price, what we say about it, and the price to pull. */
export function Top({ report, subject, horizon, onHorizon, onTry, tried, earlier, actions, notice }: Props) {
  const [now] = useState(() => new Date())
  const { phone } = useViewport()
  const field = useRef<FieldHandle>(null)
  const day = dayAhead([subject.target], now)
  const everyDay = tradesEveryDay(report.class)
  const old = expired(report.asOf, everyDay, horizon, now)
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
        <p className="asset-says">{short(subject, horizon, day).map((s, i) => <span key={i} className={s.soft ? 'soft' : undefined}>{i > 0 && ' '}{s.text}</span>)}</p>
        {old && <p className="asset-notice" role="status"><b>This forecast has run out.</b> It’s from {pastDay(report.asOf, now).replace('on ', '')}. Refresh it before you go by it.</p>}
        {notice}
        <div className="asset-controls">
          <HorizonSwitch value={horizon} onChange={onHorizon} day={day.label} />
          <div className="asset-actions">{actions}</div>
        </div>
        <Field ref={field} subject={subject} dates={report.chart.dates} closes={report.chart.close} horizon={horizon} onTry={onTry} />
        <div className="asset-reading">
          <p aria-live="polite">{reading(subject, horizon, tried)}</p>
          {tried && <button className="txt" onClick={() => field.current?.putBack()}>Put it back</button>}
        </div>
      </div>
    </div>
  )
}
