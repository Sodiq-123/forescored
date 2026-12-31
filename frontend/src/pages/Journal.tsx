import { useCallback, useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { api, type Journal as JournalT, type PracticeState, type Status } from '../api'
import { useLatest } from '../hooks'
import { plural } from '../journal/figures'
import { lessonsFor } from '../journal/lessons'
import { Alerts, Rules } from '../journal/Settings'
import { Checks, Standing } from '../journal/Standing'
import { Trade } from '../journal/Trade'
import { TradeForm } from '../journal/TradeForm'
import { useIsAdmin } from '../session'
import '../journal/journal.css'

export default function Journal() {
  const [j, setJ] = useState<JournalT | null>(null)
  const [status, setStatus] = useState<Status | null>(null)
  const [err, setErr] = useState('')
  const [params] = useSearchParams()
  const [form, setForm] = useState(() => params.has('symbol'))
  const isAdmin = useIsAdmin()
  const latest = useLatest()
  const load = useCallback(() => latest(api.journal(), (x) => { setJ(x); setErr('') }, (e) => setErr(e.message)), [latest])
  useEffect(() => {
    load()
    api.status().then(setStatus).catch(() => {})
  }, [load])
  const show = (on: boolean) => {
    setForm(on)
    window.scrollTo({ top: 0 })
  }

  if (!j) {
    return (
      <div className="sky">
        <div className="wrap opening">
          <h1>Journal</h1>
          <p className="lead" role={err ? 'alert' : 'status'}>{err ? <>Your journal didn’t load. {err} <button className="txt" onClick={load}>Try again</button></> : 'Working out what your trades are worth…'}</p>
        </div>
      </div>
    )
  }
  const lessons = lessonsFor(j)
  return (
    <>
      {form ? <TradeForm j={j} onDone={() => { show(false); load() }} onCancel={() => show(false)} /> : <Standing j={j} onNew={() => show(true)}><Checks j={j} /></Standing>}
      <div className="wrap journal">
        {err && <p className="journal-problem" role="alert">We couldn’t get the latest, so this may be out of date. {err} <button className="txt" onClick={load}>Try again</button></p>}
        {j.open.length > 0 && (
          <section>
            <h2 className="section-title">Open now</h2>
            <ul className="plain-list">{j.open.map((p) => <Trade key={p.id} p={p} settings={j.settings} onChange={load} />)}</ul>
          </section>
        )}
        {j.closed.length > 0 && (
          <section>
            <h2 className="section-title">Closed</h2>
            <p className="soft journal-under">Newest first. If the price reached a stop or a target, it crossed the words out. We know only the price in and the price out, so the line between them is straight.</p>
            <ul className="plain-list">{[...j.closed].reverse().map((p) => <Trade key={p.id} p={p} settings={j.settings} onChange={load} />)}</ul>
          </section>
        )}
        {(j.closed.length > 0 || j.open.length > 0) && (
          <section>
            <h2 className="section-title">What your record shows</h2>
            {lessons.length ? <ul className="plain-list journal-lessons">{lessons.map(([a, b]) => <li key={a}><h3>{a}</h3><p>{b}</p></li>)}</ul>
              : <p className="journal-under">{j.closed.length < 3 ? `Close a few trades and patterns will show here: stops that didn’t hold, winners cut short, fees adding up. ${j.closed.length ? `${plural(j.closed.length, 'closed trade')} so far.` : ''}` : 'Nothing stands out yet: no falls past a stop, and no single trade carrying the rest.'}</p>}
          </section>
        )}
      </div>
      <ToPractice />
      <div className="wrap journal journal-last">
        <Rules s={j.settings} onDone={load} />
        {isAdmin && <Alerts on={!!status?.alerts} />}
      </div>
    </>
  )
}

function ToPractice() {
  const [s, setS] = useState<PracticeState | null>(null)
  useEffect(() => { api.practice().then(setS).catch(() => {}) }, [])
  const now = s?.current
  return (
    <section className="night journal-practice">
      <div className="wrap">
        <h2>Would you have bought?</h2>
        <p>Ten real days from the past, with the name and the date hidden. You find out in seconds, not weeks.{now ? ` You’re on round ${now.n} of ${now.of}.` : s && s.done > 0 ? ` You’ve done ${plural(s.done, 'round')} so far.` : ''}</p>
        <Link className="slab-go alone" to="/journal/practice">{now ? 'Carry on' : s?.finished ? 'Practise again' : 'Start 10 rounds'}</Link>
      </div>
    </section>
  )
}
