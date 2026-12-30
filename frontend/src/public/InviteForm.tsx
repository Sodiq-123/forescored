import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { publicApi } from '../api'
import { looksLikeEmail } from '../format'

export function InviteForm() {
  const [email, setEmail] = useState('')
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const [sent, setSent] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  const done = useRef<HTMLParagraphElement>(null)
  // The form goes away once it's sent; keep the keyboard's place on the message.
  useEffect(() => { if (sent) done.current?.focus() }, [sent])

  const refuse = (why: string) => {
    setErr(why)
    input.current?.focus()
  }
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (busy) return
    const address = email.trim()
    if (!address) return refuse('Add your email address first.')
    if (!looksLikeEmail(address)) return refuse('That doesn’t look like an email address. Check it and try again.')
    setBusy(true)
    setErr('')
    try {
      await publicApi.requestInvite(address)
      setSent(true)
    } catch (e) {
      refuse((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="invite-form">
      {!sent && (
        <form onSubmit={submit} noValidate aria-busy={busy}>
          <label htmlFor="invite-email">Your email address</label>
          <div>
            <input ref={input} id="invite-email" type="email" autoComplete="email" maxLength={254} aria-invalid={!!err} aria-describedby="invite-note" value={email} onChange={(e) => { setEmail(e.target.value); setErr('') }} />
            <button className="primary lg" aria-disabled={busy}>{busy ? 'Sending…' : 'Ask for an invite'}</button>
          </div>
          <p id="invite-note" className="sm">
            {err ? <span role="alert">{err}</span> : <span className="soft">We’ll write when there’s a place, and use your address for nothing else.</span>}
          </p>
        </form>
      )}
      <div role="status">{sent && <p ref={done} tabIndex={-1} className="invite-sent">Thanks. You’re on the list, and we’ll write when there’s a place for you.</p>}</div>
      <p className="sm">Already have one? <Link to="/signup">Create your account</Link></p>
    </div>
  )
}
