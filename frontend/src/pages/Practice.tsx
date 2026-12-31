// Practice rounds: decide on a real past day with everything that names it hidden, then watch the month after.
// Backend: internal/learn/practice.go.
import { useCallback, useEffect, useState } from 'react'
import { api, type PracticeRound, type PracticeState } from '../api'
import { useLatest } from '../hooks'
import { Answer, Decide } from '../practice/Play'
import { Start } from '../practice/Start'
import { Summary } from '../practice/Summary'
import '../journal/plan.css'
import '../practice/practice.css'

const LOOK_AGAIN = 5000 // ms, while the app's view of the day is still being worked out

export default function Practice() {
  const [s, setS] = useState<PracticeState | null>(null)
  const [shown, setShown] = useState<PracticeRound | null>(null) // the answer just revealed
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const latest = useLatest()
  const load = useCallback(() => latest(api.practice(), (x) => { setS(x); setErr('') }, (e) => setErr(e.message)), [latest])
  useEffect(() => { load() }, [load])

  const waiting = !!s?.current?.working || (!!shown && !shown.appLine)
  useEffect(() => {
    if (!waiting) return
    const t = window.setInterval(() => {
      latest(api.practice(), (next) => {
        setS(next)
        const r = shown && next.rounds.find((x) => x.id === shown.id)
        if (r?.appLine) setShown(r)
      }, () => { /* the next look tries again */ })
    }, LOOK_AGAIN)
    return () => window.clearInterval(t)
  }, [waiting, shown, latest])

  const start = async () => {
    setBusy(true)
    setErr('')
    try {
      await latest(api.startPractice(), (x) => {
        setS(x)
        setShown(null)
        window.scrollTo({ top: 0 })
      }, (e) => setErr(e.message))
    } finally {
      setBusy(false)
    }
  }
  const next = async () => {
    await load()
    setShown(null)
    window.scrollTo({ top: 0 })
  }

  return (
    <div className="night practice">
      {err && <p className="wrap practice-err" role="alert">{err} <button className="txt" onClick={load}>Try again</button></p>}
      {!s ? !err && <div className="wrap practice-top"><h1>Practice</h1><p className="practice-lead" role="status">Getting your rounds…</p></div>
        : shown ? <Answer key={shown.id} r={shown} s={s} onNext={next} fresh />
        : s.current ? <Decide key={s.current.id} r={s.current} s={s} onDone={(r) => { setShown(r); load(); window.scrollTo({ top: 0 }) }} />
        : s.finished && s.summary ? <Summary s={s} onMore={start} busy={busy} />
        : <Start busy={busy} onStart={start} />}
      {s && s.done > 0 && <p className="wrap soft sm practice-total">{s.done} {s.done === 1 ? 'round' : 'rounds'} so far, {s.bought} of them buys.</p>}
    </div>
  )
}
