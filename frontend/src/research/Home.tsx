import { useEffect, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { api, type ResearchOverview, type ResearchSubject } from '../api'
import { Loading, SearchBox } from '../components'
import { shortDate as day } from '../format'
import type { SearchPick } from '../search'
import { NotOn } from './Run'
import { Since } from './Since'
import { agoDays, daysAgo, KIND, short, usd, verdictOn } from './text'
import './paper.css'

const STEPS = [
  ['It reads.', 'Claude searches the web and reads the pages: the project’s own site and docs, filings, news and forums.'],
  ['It shows its sources.', 'Every finding links to where it came from, and it says plainly what it couldn’t check.'],
  ['It comes back.', 'Run it again later and the new report opens with what changed.'],
]

/** One question, then every answer so far. */
export function ResearchHome() {
  const [o, setO] = useState<ResearchOverview | null>(null)
  const [err, setErr] = useState('')
  const [now] = useState(() => Date.now())
  const nav = useNavigate()
  const load = () => { api.researchOverview().then((x) => { setO(x); setErr('') }).catch((e) => setErr((e as Error).message)) }
  useEffect(load, [])
  const open = (p: SearchPick) => nav(`/research/${encodeURIComponent(p.kind === 'asset' ? p.symbol : p.kind === 'coin' ? `cg:${p.id}` : p.address)}`)
  return (
    <div className="paper">
      <div className="sky">
        <div className="wrap">
          <div className="paper-ask">
            <h1>What do you want to know&nbsp;about?</h1>
            <SearchBox coins placeholder="A share, a coin, a token address" onPick={open} />
            <div className="paper-ask-foot">
              <p>One report on what it really is, who’s behind it, whether people use it, the red flags, and the honest case for and against.</p>
              {o && (o.enabled ? <Allowance o={o} /> : <NotOn />)}
            </div>
          </div>
        </div>
      </div>
      <div className="wrap paper-body">
        {err ? <p role="alert" className="paper-problem">The reports didn’t load. {err} <button className="txt" onClick={load}>Try again</button></p> : !o ? <Loading label="Getting the reports…" /> : (
          <section aria-labelledby="paper-reports">
            <div className="paper-head">
              <h2 id="paper-reports">{o.subjects?.length ? 'Reports so far' : 'No reports yet'}</h2>
              <p className="soft">A verdict is about the project, not the price.</p>
            </div>
            {o.subjects?.length ? <ul className="plain-list">{o.subjects.map((s) => <Verdict key={s.subject} s={s} now={now} />)}</ul>
              : <p className="paper-first">Your first verdict goes here.</p>}
          </section>
        )}
        <section>
          <h2 className="vh">How research works</h2>
          <ol className="paper-steps plain-list">{STEPS.map(([title, text]) => <li key={title}><h3>{title}</h3><p>{text}</p></li>)}</ol>
          <p className="soft paper-under">It takes a few minutes, and runs only when you ask.</p>
        </section>
      </div>
    </div>
  )
}

function Allowance({ o }: { o: ResearchOverview }) {
  const a = o.allowance
  if (!a) return null
  return a.limit >= 0
    ? <p>You’ve used <b>{a.used} of {a.limit}</b> research reports this month. Reading reports is always free.</p>
    : <p>Spent this month: <b>{usd(o.spent)}</b> of your {usd(o.budget)} budget. About {usd(o.estimate)} a report, with {o.model}.</p>
}

function Verdict({ s, now }: { s: ResearchSubject; now: number }) {
  const symbol = s.kind === 'token' ? short(s.subject) : s.symbol || short(s.subject)
  return (
    <li>
      <Link className="paper-verdict" to={`/research/${encodeURIComponent(s.subject)}`}>
        <span className="paper-verdict-say">{verdictOn(s.name || short(s.subject), s.fundamentals)}</span>
        <span className="paper-verdict-facts">
          {s.identity && <b>⚠ {s.identity}</b>}
          {s.headline && <span>{s.headline}</span>}
          <span className="soft">{symbol}, {(KIND[s.kind] ?? s.kind).toLowerCase()}. {day(s.last)}, {agoDays(daysAgo(s.last, now))}.</span>
          {s.price > 0 && s.priceNow ? <span className="soft">Price since: {Math.abs(s.priceNow / s.price - 1) < 0.0005 ? 'no change' : <Since from={s.price} to={s.priceNow} />}</span> : null}
        </span>
      </Link>
    </li>
  )
}
