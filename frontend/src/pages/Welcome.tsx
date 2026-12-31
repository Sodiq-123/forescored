import { useEffect, useRef, useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { auth, type Profile, type ProfileInput, type ProfileView, type QuizQuestion } from '../api'
import { Loading } from '../components'
import { useAuth, useMe } from '../session'
import { Choices } from '../welcome/Choices'
import { Example } from '../welcome/Example'
import { Results } from '../welcome/Results'
import { QUIZ_CHANGES, STEPS } from '../welcome/steps'
import '../welcome/welcome.css'

const empty = (p: Profile): ProfileInput => ({
  experience: p.experience, goals: p.goals ?? [], horizon: p.horizon, interests: p.interests ?? [],
  dropReaction: p.dropReaction, detail: p.detail, wording: p.wording ?? '', status: p.status,
})
const listOf = (v: string | string[]) => (Array.isArray(v) ? v : v ? [v] : [])

/** The setup: one question to a screen, beside an example forecast that changes with the answers. */
export default function Welcome() {
  const me = useMe()
  const { refresh } = useAuth()
  const nav = useNavigate()
  const [at, setAt] = useState(-1) // -1 is the start; after the questions come the knowledge check's own
  const [p, setP] = useState<ProfileInput>(() => empty(me.profile))
  const [questions, setQuestions] = useState<QuizQuestion[] | null>(null)
  const [answers, setAnswers] = useState<Record<string, number>>({})
  const [result, setResult] = useState<ProfileView | null>(null)
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const heading = useRef<HTMLHeadingElement>(null)

  useEffect(() => {
    auth.quiz().then(setQuestions).catch((e) => setErr((e as Error).message))
  }, [])
  // A new question is read out, and starts at the top.
  const moved = useRef(false)
  useEffect(() => {
    if (moved.current) heading.current?.focus({ preventScroll: true })
    window.scrollTo({ top: 0 })
  }, [at, result])
  const go = (to: number) => { moved.current = true; setErr(''); setAt(to) }

  const save = async (status: 'done' | 'skipped', withQuiz: boolean) => {
    setBusy(true)
    setErr('')
    try {
      const r = await auth.saveProfile({ ...p, status, quizAnswers: withQuiz ? answers : undefined })
      await refresh()
      if (status === 'skipped') nav('/', { replace: true })
      else setResult(r)
    } catch (e) {
      setErr((e as Error).message)
    } finally {
      setBusy(false)
    }
  }
  if (result) return <Results view={result} questions={questions ?? []} answers={answers} heading={heading} />

  const step = STEPS[at], n = at - STEPS.length, q = questions?.[n]
  const last = !!questions && n === questions.length - 1
  const ready = at < 0 || (step ? listOf(p[step.key]).length > 0 : last ? Object.keys(answers).length > 0 : !!questions)
  const next = (e: FormEvent) => {
    e.preventDefault()
    if (!ready || busy) return
    if (last) save('done', true)
    else go(at + 1)
  }
  const name = me.user.name.split(' ')[0]
  const problem = err && <p role="alert" className="welcome2-problem"><b>That didn’t work.</b> {err}</p>

  return (
    <div className="sky welcome2">
      <form className="welcome2-ask" onSubmit={next}>
        {at < 0 ? (
          <>
            <h1 ref={heading} tabIndex={-1} className="welcome2-hello">Six questions{name && `, ${name}`}.</h1>
            <p className="lead">About two minutes, so the app shows what matters to you and explains it at the right level. The example changes as you answer.</p>
            <p className="lead"><b>Your answers never change a forecast, a test result or a warning:</b> those are the same for everyone. Change any answer later on About you, which shows exactly what each one does.</p>
          </>
        ) : step ? (
          <>
            <p className="welcome2-count">{at + 1} of {STEPS.length + 1}</p>
            <h1 ref={heading} tabIndex={-1} className={step.ask.length > 50 ? 'long' : undefined}>{step.ask}</h1>
            {step.hint && <p className="soft">{step.hint}</p>}
            <Choices key={step.key} name={step.key} label={step.ask} opts={step.opts} multi={step.multi} value={listOf(p[step.key])} onChange={(v) => setP((x) => ({ ...x, [step.key]: step.multi ? v : v[0] }))} />
          </>
        ) : (
          <>
            <p className="welcome2-count">{STEPS.length + 1} of {STEPS.length + 1}: a quick knowledge check{questions && `, ${n + 1} of ${questions.length}`}</p>
            {!q ? !err && <Loading label="Loading…" /> : (
              <>
                <h1 ref={heading} tabIndex={-1} className="long">{q.text}</h1>
                {n === 0 && <p className="soft">Five questions. Not a test you can fail: it sets how much the app explains. You’ll see the answers at the end.</p>}
                <Choices key={q.id} name={q.id} label={q.text} opts={q.options.map((o, j) => ({ v: String(j), label: o }))} value={answers[q.id] != null ? [String(answers[q.id])] : []} onChange={([v]) => setAnswers((a) => ({ ...a, [q.id]: Number(v) }))} />
              </>
            )}
          </>
        )}
        {problem}
        <div className="welcome2-go">
          <button className="slab-go alone" disabled={!ready || busy}>{busy ? 'Saving…' : at < 0 ? 'Start' : last ? 'See my answers' : 'Next'}</button>
          {at >= 0 && <button type="button" className="txt" onClick={() => go(at - 1)}>Back</button>}
          {at < 0 && <button type="button" className="txt" disabled={busy} onClick={() => save('skipped', false)}>Skip for now</button>}
          {n >= 0 && <button type="button" className="txt" disabled={busy} onClick={() => save('done', false)}>Skip the knowledge check</button>}
        </div>
      </form>
      <Example answers={{ experience: p.experience, horizon: p.horizon, interests: p.interests }} changes={at < 0 ? undefined : step ? step.changes : QUIZ_CHANGES} />
    </div>
  )
}
