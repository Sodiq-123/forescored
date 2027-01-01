// Step 2 of personalisation: what the app learns from what you do. It asks
// before changing anything, says why, and lets you undo, pause or forget
// (on About you: src/you/Learned.tsx).
import { useEffect, useState } from 'react'
import { api, type ReminderSet, type Suggestion } from './api'
import { useAuth } from './session'
import './you/worth.css'

const money = (x: number) => `${x < 0 ? '−' : ''}$${Math.abs(x).toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`

// ------------------------------------------------------------- Today

/** One suggestion at a time, under the greeting on Today. */
export function SuggestionCard() {
  const { refresh } = useAuth()
  const [s, setS] = useState<Suggestion | null>(null)
  const [phase, setPhase] = useState<'ask' | 'done' | 'undone' | 'later'>('ask')
  const [why, setWhy] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')

  useEffect(() => {
    api.suggestion().then((r) => setS(r.suggestion)).catch(() => {})
  }, [])

  if (!s) return null
  const answer = async (a: 'yes' | 'no' | 'undo') => {
    setBusy(true)
    setErr('')
    try {
      await api.answerSuggestion(s.id, a)
      setPhase(a === 'yes' ? 'done' : a === 'no' ? 'later' : 'undone')
      if (s.kind === 'horizon' || s.kind === 'detail' || s.kind === 'level') await refresh() // the settings changed
    } catch (e) {
      setErr((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  if (phase !== 'ask') {
    const text = phase === 'done' ? s.card.done : phase === 'undone' ? s.card.undo : 'Got it. It won’t ask about this again for a while. Everything it has asked is on About you.'
    return (
      <section className="suggestion" aria-live="polite">
        <p>{text}{phase === 'done' && <> <button className="txt" disabled={busy} onClick={() => answer('undo')}>Undo</button></>}</p>
        {err && <p className="sm">{err}</p>}
      </section>
    )
  }
  return (
    <section className="suggestion" aria-labelledby="suggestion">
      <p className="sm soft">A suggestion, from what you do</p>
      <h2 id="suggestion">{s.card.say}</h2>
      <p className="soft">{s.card.more}</p>
      <div className="suggestion-answers">
        <button className="primary" disabled={busy} onClick={() => answer('yes')}>{s.card.yes}</button>
        <button className="txt" disabled={busy} onClick={() => answer('no')}>{s.card.no}</button>
        <button className="txt" onClick={() => setWhy(!why)} aria-expanded={why}>{why ? 'Hide why' : 'Why this?'}</button>
      </div>
      {why && (
        <ul className="sm soft">
          {s.card.why.map((w) => <li key={w}>{w}</li>)}
          <li>“{s.card.no}” waits {s.kind === 'remove' ? '90' : '30'} days before asking again. Everything it learns is listed on About you, where you can pause it or make it forget.</li>
        </ul>
      )}
      {err && <p className="sm">{err}</p>}
    </section>
  )
}

// ------------------------------------------------------------- Journal

/** "Worth a look" facts from your own record, shown while planning a trade.
 * Give it key={symbol}: an answer for one symbol must not carry over to the next. */
export function WorthALook({ symbol, amount, entry, stop, fee }: { symbol: string; amount?: number; entry?: number; stop?: number; fee: number }) {
  const [set, setSet] = useState<ReminderSet | null>(null)
  const [done, setDone] = useState('')
  const [err, setErr] = useState('')
  const [why, setWhy] = useState(false)
  useEffect(() => {
    if (!symbol) return
    const id = setTimeout(() => api.reminders(symbol).then(setSet).catch(() => setSet(null)), 600)
    return () => clearTimeout(id)
  }, [symbol])

  if (!symbol || !set) return null
  if (done) return <p className="soft" aria-live="polite">{done}</p>
  if (set.muted || set.items.length === 0) return null

  const gapLine = () => {
    if (!amount || !entry || !stop || stop >= entry) return ' A stop limits a loss; it doesn’t guarantee it.'
    const qty = amount / (1 + fee) / entry
    const planned = amount - qty * stop * (1 - fee)
    const gapped = amount - qty * stop * (1 - set.gapPct) * (1 - fee)
    return ` On this trade, the same gap would turn the planned ${money(planned)} loss into about ${money(gapped)}.`
  }
  const answer = async (a: 'noted' | 'muted') => {
    setErr('')
    try {
      await api.answerReminder(set.class, a, set.items[0].title)
    } catch (e) {
      setErr((e as Error).message)
      return
    }
    setDone(a === 'noted' ? 'Noted.' : `Reminders are off for ${set.classLabel} trades. Turn them back on under About you → What it’s learned.`)
  }
  return (
    <div className="worth worth2" role="note" aria-label="Worth a look">
      <p className="soft sm">Worth a look</p>
      <ul className="plain-list">
        {set.items.map((r) => <li key={r.key}><b>{r.title}</b><p>{r.key === 'gap' ? gapLine() : r.detail} <span className="soft">{r.count}</span></p></li>)}
      </ul>
      <p className="worth2-answers">
        <button type="button" className="txt" onClick={() => answer('noted')}>Noted</button>
        <button type="button" className="txt" onClick={() => answer('muted')}>Not on {set.classLabel} trades</button>
        <button type="button" className="txt" onClick={() => setWhy(!why)} aria-expanded={why}>{why ? 'Hide why' : 'Why this?'}</button>
      </p>
      {err && <p role="alert">{err}</p>}
      {why && (
        <ul className="sm soft">
          <li>These are counts from your own closed trades, not predictions.</li>
          <li>Comparisons, such as trades with and without a forecast that passed its test, wait until each side has at least 8 trades, and appear only if the difference is unlikely to be luck.</li>
          <li>“Not on {set.classLabel} trades” turns these off for that kind of trade. Turn them back on under About you.</li>
        </ul>
      )}
    </div>
  )
}
