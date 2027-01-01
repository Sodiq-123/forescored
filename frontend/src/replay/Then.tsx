import { useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import type { HorizonForecast, Report } from '../api'
import { fullDay, shortDay } from '../forecasts/days'
import { hasRange } from '../forecasts/subject'
import { money, pct, signalText, spct } from '../format'
import { AnalogsTab, BacktestTab, DriversTab, RiskTab, WhyTab } from '../pages/Asset'
import type { HorizonKey } from '../stage/forecast'
import { AHEAD } from './words'
import { share } from '../forecasts/howOften'

// The names in links stay as they were; people read the second word.
const TABS = [['Why', 'Why'], ['Drivers', 'What moved it'], ['Analogs', 'Similar days'], ['Backtest', 'Track record'], ['Risk plan', 'If you held it']] as const

/** The whole analysis for that day: the odds at each distance, then the evidence for the chosen one. */
const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

export function Then({ rep, h, onHorizon }: { rep: Report; h: HorizonForecast; onHorizon: (h: HorizonKey) => void }) {
  const [open, setOpen] = useState(false)
  return (
    <section className="wrap replay2-analysis">
      <div className="replay2-head">
        <h2 className="section-title">The analysis as it looked then</h2>
        <p className="soft">{rep.historyBars.toLocaleString()} days of prices were available at the time. <button className="txt" onClick={() => setOpen(!open)} aria-expanded={open}>{open ? 'Hide it' : 'Show it'}</button></p>
      </div>
      {open && (
        <>
          <div className="then-odds" role="group" aria-label="How far ahead">
            {rep.horizons.map((x) => <Odds key={x.key} h={x} rep={rep} on={x.key === h.key} pick={() => onHorizon(x.key as HorizonKey)} />)}
          </div>
          {h.available && <Evidence h={h} rep={rep} />}
        </>
      )}
    </section>
  )
}

function Odds({ h, rep, on, pick }: { h: HorizonForecast; rep: Report; on: boolean; pick: () => void }) {
  const name = AHEAD[h.key] ?? h.label
  if (!h.available) return <article><h3>{name}</h3><p className="soft">{h.reason ?? 'Not available'}</p></article>
  const cash = (x: number) => money(x, rep.currency)
  return (
    <article className={on ? 'on' : undefined}>
      <button aria-pressed={on} onClick={pick}>
        <span className="name">{name}</span>
        <span className="big">{pct(h.pUp, 0)}</span>
        <span>chance it’s higher by {h.key === '1y' ? fullDay(h.targetDate) : shortDay(h.targetDate)}</span>
      </button>
      <dl>
        <div><dt>Usually</dt><dd>{pct(h.baseRate, 0)}</dd></div>
        {hasRange(h) && <div><dt>{capital(share(h.range?.often))} land</dt><dd>{cash(h.priceTargets.p10)} to {cash(h.priceTargets.p90)}</dd></div>}
        {hasRange(h) && <div><dt>Middle price</dt><dd>{cash(h.priceTargets.p50)}</dd></div>}
        {hasRange(h) && <div><dt>Average move</dt><dd>{spct(h.expectedReturn)}</dd></div>}
        {h.options && <div><dt title={`From option prices for the ${h.options.expiry} expiry, scaled to the target date`}>Options implied</dt><dd>±{pct(h.options.impliedMove)}</dd></div>}
        <div><dt>Conviction</dt><dd>{h.conviction} of 100</dd></div>
        {h.earningsInside && <div><dt title={h.earningsNote}>Earnings</dt><dd>{h.earningsUnchecked ? 'Probably due before then' : 'Due before then'}</dd></div>}
      </dl>
    </article>
  )
}

function Evidence({ h, rep }: { h: HorizonForecast; rep: Report }) {
  const [params, setParams] = useSearchParams()
  const tab = TABS.find(([k]) => k === params.get('tab'))?.[0] ?? 'Why'
  const setTab = (t: string) => setParams((p) => { p.set('tab', t); return p }, { replace: true })
  return (
    <div className="then-evidence">
      <h3>{AHEAD[h.key] ?? h.label}: why it said “{signalText(h.signal)}”</h3>
      <p className="soft">{signalText(h.statusNote)}</p>
      <div className="tabs" role="group" aria-label="The evidence">
        {TABS.map(([k, label]) => <button key={k} aria-pressed={tab === k} className={tab === k ? 'active' : ''} onClick={() => setTab(k)}>{label}</button>)}
      </div>
      <div className="panel-body">
        {tab === 'Why' && <WhyTab h={h} />}
        {tab === 'Drivers' && <DriversTab h={h} />}
        {tab === 'Analogs' && <AnalogsTab h={h} />}
        {tab === 'Backtest' && <BacktestTab h={h} />}
        {tab === 'Risk plan' && <RiskTab h={h} report={rep} />}
      </div>
    </div>
  )
}
