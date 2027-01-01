import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { api, type Today as TodayData, type TodayBigMove, type TodayMarked, type TodayRow, type TodayStep } from '../api'
import { Loading, SearchBox } from '../components'
import { ForecastList, type ListRow } from '../forecasts/ForecastList'
import { dayAhead, dayMonth, localDate, pastDay, pastDayShort, weekday } from '../forecasts/days'
import { examples } from '../forecasts/examples'
import { Chance, Move } from '../forecasts/Figures'
import { bigMovesTest, byInterest, footnote, headline, markedSummary, names } from '../forecasts/headline'
import { lastEnd } from '../forecasts/runOut'
import { fromToday, tradesEveryDay, type Subject } from '../forecasts/subject'
import { ago, fmtDate } from '../format'
import { useLatest } from '../hooks'
import { SuggestionCard } from '../learn'
import type { SearchPick } from '../search'
import { useMe } from '../session'
import type { HorizonKey } from '../stage/forecast'
import './today.css'

const RELOAD = 60_000
const PLAIN = 'today:plain' // whether this browser shows just the picture

export default function Today() {
  const me = useMe()
  const [data, setData] = useState<TodayData | null>(null)
  const [now, setNow] = useState(() => new Date())
  const [err, setErr] = useState('')
  const [horizon, setHorizon] = useState<HorizonKey>(me.settings.horizon)
  const [plain, setPlain] = useState(() => localStorage.getItem(PLAIN) === 'yes')

  const latest = useLatest()
  const load = useCallback(() => latest(api.today(true), (d) => {
    setErr('')
    setNow(new Date())
    // Keeping the old object when nothing changed leaves a price being tried where it is.
    setData((old) => (JSON.stringify(old) === JSON.stringify(d) ? old : d))
  }, (e) => setErr(e.message)), [latest])
  useEffect(() => {
    load()
    const id = setInterval(load, RELOAD)
    return () => clearInterval(id)
  }, [load])

  const ended = lastEnd((data?.rows ?? []).flatMap((r) => r.ranges), now)
  const list = useMemo(() => (data?.rows ?? []).map((row) => ({ row, subject: fromToday(row, ended) })), [data, ended])
  const analysed = list.filter(({ row }) => row.analysed)
  const fresh = analysed.filter(({ subject }) => subject.ranOut?.[horizon] == null)
  const subjects = fresh.map((x) => x.subject)
  const empty = !!data && !list.length
  const day = dayAhead(analysed.flatMap(({ subject: s }) => (s.ranOut?.['1d'] == null ? [s.target] : [])), now)

  const togglePlain = () => {
    localStorage.setItem(PLAIN, plain ? 'no' : 'yes')
    setPlain(!plain)
  }

  return (
    <>
      <div className="sky">
        <div className="wrap today-top">
          <h1>
            {data ? <Headline list={subjects} empty={empty} waiting={list.length > analysed.length} ranOut={analysed.length > 0} horizon={horizon} day={day} now={now} /> : 'Today'}
          </h1>
          <div className="today-side sm">
            <p className="soft"><When rows={analysed.map((x) => x.row)} data={data} now={now} /></p>
            {data && !empty && <OneThing step={data.step} onChange={load} />}
          </div>
        </div>
      </div>
      <div className="wrap today">
        {err && <p className="problem" role="alert">{data ? 'We couldn’t get the latest, so this may be out of date.' : 'Your list didn’t load.'} {err} <button className="txt" onClick={load}>Try again</button></p>}
        {!data ? !err && <Loading label="Getting your list…" /> : empty ? <Empty horizon={horizon} onHorizon={setHorizon} onAdded={load} /> : (
          <>
            <ForecastList label="Your list, least usual first" rows={rowsOf(list, horizon, now, load)} horizon={horizon} onHorizon={setHorizon} day={day.label} plain={plain} />
            <div className="today-notes sm soft">
              <Footnote list={subjects} horizon={horizon} />
              <div>
                <span className="hint">Point at a row to try a price. </span>
                <button className="txt" onClick={togglePlain}>{plain ? 'Show every figure' : 'Show just the picture'}</button>
              </div>
            </div>
          </>
        )}
        <SuggestionCard />
        {data && <After data={data} now={now} />}
      </div>
    </>
  )
}

function Headline({ list, empty, waiting, ranOut, horizon, day, now }: { list: Subject[]; empty: boolean; waiting: boolean; ranOut: boolean; horizon: HorizonKey; day: ReturnType<typeof dayAhead>; now: Date }) {
  if (empty) return <>Your list is empty. <span className="soft">Below is an example of what this page will show.</span></>
  if (!list.length && ranOut) return <>These forecasts have run out. <span className="soft">Ask for new ones below, or wait for the next update.</span></>
  if (!list.length) return <>{waiting ? 'Your forecasts aren’t ready yet.' : 'Today'}</>
  return headline(list, horizon, day, now).map((s, i) => <span key={i} className={s.soft ? 'soft' : undefined}>{i ? ' ' : ''}{s.text}</span>)
}

/** The date, and which day's prices these are. */
function When({ rows, data, now }: { rows: TodayRow[]; data: TodayData | null; now: Date }) {
  const today = now.toLocaleDateString('en-GB', { weekday: 'long', day: 'numeric', month: 'long' })
  const closes = [...new Set(rows.filter((r) => !tradesEveryDay(r.class)).map((r) => r.asOf))]
  const coins = rows.some((r) => tradesEveryDay(r.class))
  const last = closes.length === 1 ? closes[0] : ''
  const close = !last ? '' : last === localDate(now) ? 'today’s close' : pastDay(last, now).replace('on ', '') + '’s close'
  return (
    <>
      {today}.{' '}
      {close && <>{coins ? 'Shares and funds are' : 'Prices are'} from {close.startsWith(weekday(last || localDate(now))) || close.startsWith('today') ? close : `the close on ${pastDay(last, now).replace('on ', '')}`}. </>}
      {data?.asOf && `Last updated ${ago(data.asOf)}.`}
    </>
  )
}

function rowsOf(list: { row: TodayRow; subject: Subject }[], h: HorizonKey, now: Date, reload: () => Promise<void>): ListRow[] {
  const order = byInterest(list.map((x) => x.subject), h)
  return order.map((subject) => {
    const { row } = list.find((x) => x.subject === subject)!
    let message: ReactNode
    if (!row.analysed) message = 'No forecast yet. It needs at least 300 days of prices.'
    else if (subject.ranOut?.[h] != null) message = <RunOut row={row} target={subject.ranOut[h]} reload={reload} />
    return { subject, message, moved: row.asOf && pastDayShort(row.asOf, now) }
  })
}

function RunOut({ row, target, reload }: { row: TodayRow; target: string; reload: () => Promise<void> }) {
  const [state, setState] = useState<'' | 'busy' | 'failed' | 'same'>('')
  const again = async () => {
    setState('busy')
    try {
      await api.runReport(row.symbol, true, true)
      await reload()
      setState('same') // still here: there were no newer prices
    } catch {
      setState('failed')
    }
  }
  if (state === 'busy') return <>Working on a new forecast…</>
  return (
    <span className="expired">
      {state === 'failed' ? 'That didn’t work. ' : state === 'same' ? 'There are no newer prices yet. ' : `This one ran out${target ? ` on ${dayMonth(target)}` : ''}. `}
      <button className="txt" onClick={again}>{state ? 'Try again' : 'Get a new one'}</button>
    </span>
  )
}

function Footnote({ list, horizon }: { list: Subject[]; horizon: HorizonKey }) {
  const { lead, text } = footnote(list, horizon)
  return <p>{lead && <b>{lead}</b>}{text}</p>
}

/** At most one suggestion a day; saying "not today" doesn't bring up another. */
function OneThing({ step, onChange }: { step: TodayStep | null; onChange: () => Promise<void> }) {
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const act = async (action: 'skip' | 'undo') => {
    setBusy(true)
    setErr('')
    try {
      await api.todayStep(step!.id, action)
      await onChange()
    } catch (e) {
      setErr((e as Error).message)
    } finally {
      setBusy(false)
    }
  }
  if (!step) return <p>Nothing needs you today.</p>
  return (
    <div className="one-thing" aria-live="polite">
      {step.skipped ? <p>Put off until tomorrow. <button className="txt" disabled={busy} onClick={() => act('undo')}>Undo</button></p> : (
        <>
          <p><b>{step.title}</b> <span className="soft more-on-it">{step.body}</span></p>
          <p className="do">
            <Link className="txt" to={step.link} onClick={() => { api.todayStep(step.id, 'done').catch(() => {}) }}>{step.action}</Link>
            <button className="txt" disabled={busy} onClick={() => act('skip')}>Not today</button>
          </p>
        </>
      )}
      {err && <p role="alert">{err}</p>}
    </div>
  )
}

/** A made-up list, so a new person can see what theirs will look like. */
function Empty({ horizon, onHorizon, onAdded }: { horizon: HorizonKey; onHorizon: (h: HorizonKey) => void; onAdded: () => Promise<void> }) {
  const me = useMe()
  const [state, setState] = useState('')
  const add = async (p: SearchPick) => {
    if (p.kind === 'coin') return
    setState('Adding it…')
    try {
      await api.addWatch(p.kind === 'asset' ? p.symbol : p.address)
      await onAdded()
      if (p.kind === 'asset') api.runReport(p.symbol, true, true).then(onAdded, () => {}) // the row says it's being analysed
      else setState('')
    } catch (e) {
      setState((e as Error).message)
    }
  }
  return (
    <>
      <section className="add-first" aria-labelledby="add-first">
        <h2 id="add-first">Add the first thing you want to follow</h2>
        <div>
          <SearchBox onPick={add} placeholder={me.settings.showTokens ? 'A share, a fund, a coin or its address' : 'A share, a fund or a coin'} />
          <p className="sm soft" role="status">{state || 'We’ll write where its price probably won’t go, and update it every morning.'}</p>
        </div>
      </section>
      <p className="example-label"><b>Example.</b> <span className="soft">Made-up assets and prices. Point at a row, or tap it, to try a price.</span></p>
      <ForecastList label="Example list" rows={examples.map((subject) => ({ subject }))} horizon={horizon} onHorizon={onHorizon} day="Tomorrow" />
    </>
  )
}

const SHOWN = ['EARNINGS', 'DATA'] // the rest of the briefing is already in the headline, the list or below

function After({ data, now }: { data: TodayData; now: Date }) {
  const lines = data.lines.filter((l) => SHOWN.includes(l.tag))
  if (!data.marked.length && !data.tokens.length && !lines.length && !data.bigMoves.length) return null
  return (
    <div className="today-after">
      {data.marked.length > 0 && <Marked marked={data.marked} now={now} />}
      {(data.tokens.length > 0 || lines.length > 0 || data.bigMoves.length > 0) && (
        <div>
          {data.bigMoves.length > 0 && <BigMoves moves={data.bigMoves} />}
          {lines.length > 0 && (
            <section>
              <h2>Worth knowing</h2>
              <ul className="plain-list">
                {lines.map((l) => <li key={l.tag + l.text}><span>{l.strong && <b>{l.strong} </b>}<span className="soft">{l.text}</span></span>{l.link && <Link to={l.link}>Details</Link>}</li>)}
              </ul>
            </section>
          )}
          {data.tokens.length > 0 && <Tokens tokens={data.tokens} />}
        </div>
      )}
    </div>
  )
}

const SAID = { up: 'Up', down: 'Down', bigger: 'A bigger move' }

function Marked({ marked, now }: { marked: TodayMarked[]; now: Date }) {
  const days = new Set(marked.map((m) => m.date))
  const only = days.size === 1 ? marked[0].date : ''
  const said = marked.filter((m) => m.said), right = said.filter((m) => m.right).length
  const title = !only ? 'The latest, marked' : pastDay(only, now) === 'today' ? 'Today, marked' : `${pastDay(only, now).replace('on ', '')}, marked`
  return (
    <section>
      <h2>{title}</h2>
      <ul className="plain-list marked">
        {marked.map((m) => {
          const text = m.said && `${SAID[m.said]}${m.chance ? `, ${Math.round(m.chance * 100)}%` : ''}`
          return (
            <li key={m.symbol}>
              <Link to={`/asset/${encodeURIComponent(m.symbol)}`}>{m.name}</Link>
              <span>{!text ? <span className="soft">Said nothing</span> : m.right ? text : <><s>{text}</s><span className="vh"> wrong</span></>}</span>
              <span><Move percent={m.return * 100} />{!only && <span className="soft"> {pastDayShort(m.date, now)}</span>}</span>
            </li>
          )
        })}
      </ul>
      <p className="sm soft">
        {markedSummary(marked.length, said.length, right)}{' '}
        <Link to="/track-record">Track record</Link>
      </p>
    </section>
  )
}

/** Every warning on the list, whichever distance ahead it is for. */
function BigMoves({ moves }: { moves: TodayBigMove[] }) {
  const date = (d: string) => fmtDate(d, { day: 'numeric', month: 'short' })
  return (
    <section>
      <h2>Big moves likelier than usual</h2>
      <ul className="plain-list">
        {moves.map((m) => (
          <li key={m.symbol}>
            <span><Link to={`/asset/${encodeURIComponent(m.symbol)}?h=${m.horizon}`}>{m.name}</Link> <span className="soft">over {(m.limit * 100).toFixed(1)}% by {date(m.target)}{m.report && `. Reports on ${date(m.report)}`}{m.unchecked && '. We couldn’t confirm its earnings date'}</span></span>
            <span><Chance chance={m.chance} usual={m.normal} /></span>
          </li>
        ))}
      </ul>
      <p className="sm soft">Up or down, we can’t say which. {bigMovesTest(moves)}</p>
    </section>
  )
}

function Tokens({ tokens }: { tokens: TodayData['tokens'] }) {
  const worst = tokens.filter((t) => t.level === 4).map((t) => t.symbol || t.name)
  return (
    <section>
      <h2>{worst.length ? `${names(worst)} ${worst.length > 1 ? 'are' : 'is'} very high risk` : 'Coin safety'}</h2>
      <ul className="plain-list">
        {tokens.map((t) => (
          <li key={t.address}>
            <span><Link to={`/token/${t.address}`}>{t.name || t.symbol}</Link> <span className="soft">{t.label}{t.top10 >= 0.3 && `. Ten wallets hold ${Math.round(t.top10 * 100)}%`}</span></span>
            <span>{t.change24h ? <Move percent={t.change24h * 100} /> : null}</span>
          </li>
        ))}
      </ul>
      <p className="sm soft">We check coins like {tokens.length > 1 ? 'these' : 'this'} for danger and never forecast them.</p>
    </section>
  )
}
