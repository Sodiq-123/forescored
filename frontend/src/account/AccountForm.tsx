import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { TypedLine } from './TypedLine'

export type Values = Record<string, string>

export interface Field {
  id: string // also its name, which password managers go by
  label: string
  type?: 'text' | 'email' | 'password'
  autoComplete: string
  hint?: string
  optional?: boolean
  maxLength?: number
  /** What's wrong with an answer, or '' */
  check?: (value: string, all: Values) => string
  /** Asks the server about an answer. Until it says yes, the answer doesn't count. */
  confirm?: { ask: (value: string) => Promise<boolean>; yes: string; no: ReactNode }
}

/** Why the server said no: about one box, or about the whole form. */
export interface Refusal { field?: string; say: ReactNode; wrongPassword?: boolean }

interface Props<T> {
  fields: Field[]
  initial?: Values
  go: string
  busy: string // what the button says meanwhile
  aside?: ReactNode // under the button
  send: (values: Values) => Promise<T>
  refuse: (e: Error) => Refusal | null // null when the page itself has dealt with it
  onProgress: (share: number) => void
  onDone: (result: T, values: Values) => void | Promise<void>
}

/**
 * A form that judges nothing until it's sent. A message that appeared as
 * someone left a box would move the button away under their finger.
 */
export function AccountForm<T>({ fields, initial, go, busy: working, aside, send, refuse, onProgress, onDone }: Props<T>) {
  const [values, setValues] = useState<Values>(() => Object.fromEntries(fields.map((f) => [f.id, initial?.[f.id] ?? ''])))
  const [wrong, setWrong] = useState<Record<string, ReactNode>>({})
  const [general, setGeneral] = useState<ReactNode>('')
  const [refused, setRefused] = useState(false) // the server said the password was wrong
  const [shown, setShown] = useState<Record<string, boolean>>({})
  const [answers, setAnswers] = useState<Record<string, { value: string; ok: boolean }>>({}) // from `confirm`
  const [busy, setBusy] = useState(false)
  const inputs = useRef<Record<string, HTMLInputElement | null>>({})
  const button = useRef<HTMLButtonElement>(null)
  const latest = useRef(values)
  const value = (id: string) => values[id] ?? ''

  const needed = fields.filter((f) => !f.optional)
  const counts = (f: Field) => {
    if (f.confirm) return !!answers[f.id]?.ok && answers[f.id].value === value(f.id).trim()
    return !f.check?.(value(f.id), values) && !(refused && f.type === 'password')
  }
  const share = needed.length ? needed.filter(counts).length / needed.length : 0
  useEffect(() => onProgress(share), [share, onProgress])

  const ask = async (f: Field, tell: boolean) => {
    const asked = (latest.current[f.id] ?? '').trim()
    if (!f.confirm || !asked || answers[f.id]?.value === asked) return
    const ok = await f.confirm.ask(asked).catch(() => null) // sending the form asks again
    if (ok === null || (latest.current[f.id] ?? '').trim() !== asked) return
    setAnswers((a) => ({ ...a, [f.id]: { value: asked, ok } }))
    if (ok || !tell) return
    setWrong((w) => ({ ...w, [f.id]: f.confirm!.no }))
    inputs.current[f.id]?.focus()
  }

  // An answer that came with the link is checked at once; then start at the first empty box.
  const opened = useRef(false)
  useEffect(() => {
    if (opened.current) return
    opened.current = true
    fields.forEach((f) => { if (value(f.id)) void ask(f, true) })
    if (matchMedia('(hover: hover)').matches) inputs.current[fields.find((f) => !value(f.id))?.id ?? '']?.focus({ preventScroll: true })
  })

  const change = (f: Field, v: string) => {
    latest.current = { ...latest.current, [f.id]: v }
    setValues(latest.current)
    // Answering again takes back what was said about this box, and about one compared with it.
    setWrong((w) => Object.fromEntries(Object.entries(w).filter(([id]) => id !== f.id && !(f.type === 'password' && fields.find((x) => x.id === id)?.type === 'password'))))
    setGeneral('')
    setRefused(false)
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (busy) return
    const found = fields.flatMap((f) => { const say = f.check?.(value(f.id), values); return say ? [[f.id, say] as const] : [] })
    setWrong(Object.fromEntries(found))
    setGeneral('')
    if (found.length) return inputs.current[found[0][0]]?.focus()
    setShown({}) // so the browser offers to save it, and nobody reads it while we wait
    setBusy(true)
    try {
      const result = await send(values)
      await onDone(result, values)
    } catch (e) {
      const why = refuse(e as Error)
      if (!why) return
      setRefused(!!why.wrongPassword)
      const input = why.field ? inputs.current[why.field] : null
      if (input) {
        setWrong({ [why.field!]: why.say })
        setAnswers((a) => Object.fromEntries(Object.entries(a).filter(([id]) => id !== why.field)))
        input.focus()
        input.select()
      } else {
        setGeneral(why.say)
        button.current?.focus()
      }
    } finally {
      setBusy(false)
    }
  }

  const box = (f: Field) => {
    const bad = wrong[f.id], password = f.type === 'password'
    const accepted = f.confirm && counts(f)
    return (
      <div className="account-field" key={f.id}>
        <div className={password ? 'account-input with-show' : 'account-input'}>
          <label htmlFor={f.id}>{f.label}{f.optional && <span> (optional)</span>}</label>
          <input
            id={f.id} name={f.id} ref={(el) => { inputs.current[f.id] = el }} type={password && shown[f.id] ? 'text' : (f.type ?? 'text')} autoComplete={f.autoComplete}
            value={value(f.id)} required={!f.optional} maxLength={f.maxLength} aria-invalid={!!bad} aria-describedby={`${f.id}-note`}
            {...(f.id !== 'name' && { autoCapitalize: 'none', autoCorrect: 'off', spellCheck: false })}
            onChange={(e) => change(f, e.target.value)} onBlur={() => ask(f, false)}
          />
          {password && (
            <button type="button" className="txt" aria-label={`${shown[f.id] ? 'Hide' : 'Show'} ${f.label.toLowerCase()}`} onClick={() => { setShown({ ...shown, [f.id]: !shown[f.id] }); inputs.current[f.id]?.focus() }}>
              {shown[f.id] ? 'Hide' : 'Show'}
            </button>
          )}
          <TypedLine value={value(f.id)} hidden={password && !shown[f.id]} />
        </div>
        <p id={`${f.id}-note`} className={bad ? 'account-note bad' : 'account-note'} aria-live="polite">{bad ?? (accepted ? f.confirm!.yes : f.hint)}</p>
      </div>
    )
  }

  return (
    <form onSubmit={submit} noValidate>
      {fields.map(box)}
      <div className="account-go">
        {general && <p className="account-note bad" role="alert">{general}</p>}
        <button ref={button} className={busy ? 'primary busy' : 'primary'} aria-disabled={busy}>
          <span>{busy ? working : go}</span>
          <svg viewBox="0 0 34 20" aria-hidden="true"><path d="M0 10H31M22 1L31 10L22 19" /></svg>
        </button>
      </div>
      {aside && <p className="account-aside">{aside}</p>}
      <p className="vh" role="status">{busy ? working : ''}</p>
    </form>
  )
}
