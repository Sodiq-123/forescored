import { useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { auth, type Effect, type ProfileInput, type ProfileView } from '../api'
import { useAuth } from '../session'
import { Choices } from '../welcome/Choices'
import { decidedBy, FIELDS, inputFrom, QUESTIONS, statement, type Key } from './statements'

/** Everything the person said, as sentences. Each is changed where it stands. */
export function Answers({ view, onSaved }: { view: ProfileView; onSaved: (v: ProfileView) => void }) {
  const [editing, setEditing] = useState<Key | null>(null)
  return (
    <ul className="plain-list you-answers">
      {view.effects.map((e) => {
        const key = FIELDS[e.field]
        return <Answer key={e.field} e={e} about={key} view={view} open={!!key && key === editing} onOpen={setEditing} onSaved={(v) => { onSaved(v); setEditing(null) }} />
      })}
    </ul>
  )
}

function Answer({ e, about, view, open, onOpen, onSaved }: { e: Effect; about?: Key | 'quiz'; view: ProfileView; open: boolean; onOpen: (k: Key | null) => void; onSaved: (v: ProfileView) => void }) {
  const by = decidedBy(e.answer)
  return (
    <li className={open ? 'open' : undefined}>
      <h3>{about ? statement(about, view) : `${e.field}: ${e.answer}`}</h3>
      <p>{by && <span className="you-by">{by.charAt(0).toUpperCase() + by.slice(1)}. </span>}{e.effect}</p>
      {about === 'quiz' ? <Link to="/welcome">{view.profile.quiz ? 'Take it again' : 'Take it'}</Link>
        : about && !open && <button className="txt" onClick={() => onOpen(about)} aria-label={`Change: ${e.field}`}>Change</button>}
      {about && about !== 'quiz' && open && <Editor about={about} view={view} onSaved={onSaved} onCancel={() => onOpen(null)} />}
    </li>
  )
}

function Editor({ about, view, onSaved, onCancel }: { about: Key; view: ProfileView; onSaved: (v: ProfileView) => void; onCancel: () => void }) {
  const { refresh } = useAuth()
  const [form, setForm] = useState<ProfileInput>(() => inputFrom(view.profile))
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const q = QUESTIONS[about], value = form[about]
  const save = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setErr('')
    try {
      const saved = await auth.saveProfile({ ...form, status: 'done' })
      await refresh()
      onSaved(saved)
    } catch (e) {
      setErr((e as Error).message)
      setBusy(false)
    }
  }
  return (
    <form className="you-editor" onSubmit={save} onKeyDown={(e) => { if (e.key === 'Escape') onCancel() }}>
      <p>{q.ask}</p>
      <Choices name={`edit-${about}`} label={q.ask} opts={q.opts} multi={q.multi} value={Array.isArray(value) ? value : [value]} onChange={(v) => setForm((f) => ({ ...f, [about]: q.multi ? v : v[0] }))} />
      {err && <p role="alert"><b>That didn’t save.</b> {err}</p>}
      <div className="you-row"><button className="slab-go alone" disabled={busy}>{busy ? 'Saving…' : 'Save'}</button><button type="button" className="txt" onClick={onCancel}>Cancel</button></div>
    </form>
  )
}
