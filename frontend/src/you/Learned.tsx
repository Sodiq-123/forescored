import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { api, type Learned as LearnedData, type LearnPick, type Suggestion } from '../api'
import { Loading } from '../components'
import { useAuth } from '../session'
import { PersonalModel } from './PersonalModel'

const day = (iso?: string) => (iso ? new Date(iso).toLocaleDateString('en-GB', { day: 'numeric', month: 'short' }) : '')
const ANSWER: Record<string, string> = { '': 'Waiting on Today', yes: 'Yes', undone: 'Yes, then undone', noted: 'Noted', muted: 'Turned off' }
const CLASS: Record<string, string> = { token: 'token', crypto: 'crypto', stock: 'stock and fund' }
const changesSettings = (s: Suggestion) => ['horizon', 'detail', 'level'].includes(s.kind)

function answerText(s: Suggestion) {
  if (s.answer !== 'no') return ANSWER[s.answer] ?? s.answer
  const kept = s.kind === 'remove' ? 'Kept it' : 'Not now'
  return s.snoozeUntil && new Date(s.snoozeUntil) > new Date() ? `${kept}, asks again ${day(s.snoozeUntil)}` : kept
}

/** Everything the app noticed, asked and concluded, with undo and forget. */
export function Learned({ onReady }: { onReady: () => void }) {
  const { refresh } = useAuth()
  const [d, setD] = useState<LearnedData | null>(null)
  const [err, setErr] = useState('')
  const [now] = useState(() => Date.now())
  const load = useCallback(() => api.learned().then(setD).catch((e) => setErr((e as Error).message)), [])
  useEffect(() => {
    load()
  }, [load])
  const ready = !!d
  useEffect(() => { if (ready) onReady() }, [ready, onReady])

  const act = async (f: () => Promise<unknown>, settings = false) => {
    setErr('')
    try {
      await f()
      if (settings) await refresh()
      await load()
    } catch (e) {
      setErr((e as Error).message)
    }
  }
  const problem = err && <p role="alert"><b>That didn’t work.</b> {err}</p>
  if (!d) return problem || <Loading label="Loading what it has learned…" />
  const h = d.habits

  return (
    <div className="you-learned">
      <div className="you-row">
        <button className="slab-go alone" onClick={() => act(() => api.learnPrefs(!d.paused, d.muted))}>{d.paused ? 'Turn learning back on' : 'Pause learning'}</button>
        <p className="soft">
          {d.paused ? 'Paused: nothing new is recorded and no suggestions are made. What it learned stays until you forget it.'
            : d.since ? `Noticing since ${day(d.since)}. ${d.events} thing${d.events === 1 ? '' : 's'} recorded in the last 90 days.` : 'Nothing recorded yet.'}
        </p>
      </div>
      {problem}

      <Part title="What it has asked you" sub="Every suggestion and your answer. Undo any of them.">
        {d.asked.length === 0 && <p>Nothing yet. Suggestions appear on Today, one a day at most, once it has noticed something.</p>}
        <ul className="plain-list you-lines">
          {d.asked.map((s) => (
            <li key={s.id}>
              <p><b>{s.card.say}</b><br /><span className="soft sm">{day(s.shownAt)}. {answerText(s)}.</span></p>
              {s.answer === 'yes' && s.kind !== 'reminder' && <button className="txt" onClick={() => act(() => api.answerSuggestion(s.id, 'undo'), changesSettings(s))}>Undo</button>}
              {s.answer === 'no' && s.snoozeUntil && Date.parse(s.snoozeUntil) > now && <button className="txt" onClick={() => act(() => api.answerSuggestion(s.id, 'again'))}>Ask again</button>}
            </li>
          ))}
          {d.muted.map((m) => (
            <li key={m}>
              <p>“Worth a look” reminders are off for {CLASS[m] ?? m} trades.</p>
              <button className="txt" onClick={() => act(() => api.learnPrefs(d.paused, d.muted.filter((x) => x !== m)))}>Turn back on</button>
            </li>
          ))}
        </ul>
      </Part>

      <Part title="What it has noticed" sub="From the asset pages you open, the watchlist view you pick and when you open the technical detail. Forgetting one deletes what it came from.">
        {d.noticed.length === 0 && <p>Nothing yet.</p>}
        <ul className="plain-list you-lines">
          {d.noticed.map((n) => (
            <li key={n.key}>
              <p><b>{n.text}</b><br /><span className="soft sm">{n.detail}</span></p>
              <button className="txt" onClick={() => act(() => api.forget(n.key))} aria-label={`Forget: ${n.text}`}>Forget</button>
            </li>
          ))}
        </ul>
      </Part>

      <Part title="How it picks suggestions for you" sub="It starts from what people in general accept, then moves towards your own answers. The thin line is everyone; the dot is you.">
        <ul className="plain-list you-lines">{d.picks.map((p) => <Pick key={p.kind} p={p} />)}</ul>
      </Part>

      <Part title="Your trading habits" sub="From your closed paper trades. Facts appear straight away; patterns only once your record clearly shows them.">
        <h4>Facts it can state now</h4>
        {h.facts.length === 0 && <p className="soft">None yet: close a few paper trades first.</p>}
        <ul className="plain-list you-lines">{h.facts.map((f) => <li key={f.key}><p><b>{f.title}</b><br /><span className="soft sm">{f.count}</span></p></li>)}</ul>
        <h4>Patterns it checks</h4>
        <ul className="plain-list you-lines">
          {h.patterns.map((p) => (
            <li key={p.key}>
              {p.found ? <p><b>{p.text}</b> {p.detail}</p> : <p>{p.title}{p.ready ? <><br /><span className="soft sm">Checked: no clear pattern.</span></> : <><Progress share={p.progress} /><span className="soft sm">{p.need}</span></>}</p>}
            </li>
          ))}
        </ul>
      </Part>

      <Part title="Your personal model" sub="A model trained only on your own trades, to spot which of your setups tend to lose. It compares your trades on a few plain questions (after a big week? near a high? did the app make an up call?), because with tens of trades anything bigger would only learn noise.">
        <PersonalModel m={d.model} onClear={() => { if (window.confirm('Delete all your practice rounds? They stop counting towards your personal model. Your paper trades stay.')) act(() => api.forget('practice')) }} />
      </Part>

      <div className="you-row you-end">
        <a href="/api/learn/export" download>Download what it has learned</a>
        <button className="txt" onClick={() => { if (window.confirm('Forget everything it has learned? Your answers, what it noticed and muted reminders are deleted. Your trades stay.')) act(() => api.forget('all')) }}>Forget everything</button>
      </div>
    </div>
  )
}

function Part({ title, sub, children }: { title: string; sub: string; children: ReactNode }) {
  return <section className="you-part"><header><h3>{title}</h3><p className="soft">{sub}</p></header><div>{children}</div></section>
}

const Progress = ({ share }: { share: number }) => <span className="you-progress" aria-hidden="true"><i style={{ width: `${Math.max(1, Math.min(1, share) * 100)}%` }} /></span>

function Pick({ p }: { p: LearnPick }) {
  const than = p.estimate - p.everyone
  const verdict = p.answered === 0 ? 'No answers yet' : than > 0.02 ? 'Shown more' : than < -0.02 ? 'Shown less' : 'As for everyone'
  return (
    <li>
      <p>
        <b>{p.label}</b>
        <span className="you-scale" role="img" aria-label={`You: ${Math.round(p.estimate * 100)}% likely to say yes. Everyone: ${Math.round(p.everyone * 100)}%.`}>
          <em style={{ left: `${p.everyone * 100}%` }} /><b style={{ left: `${p.estimate * 100}%` }} />
        </span>
        <span className="soft sm">{verdict}. {p.answered ? `You said yes ${p.yes} of ${p.answered}.` : 'Not asked yet.'}</span>
      </p>
    </li>
  )
}
