import { useEffect, useRef, useState, type FormEvent } from 'react'
import { publicApi } from '../api'

export function InviteForm() {
  const [email, setEmail] = useState('')
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const [sent, setSent] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  const done = useRef<HTMLParagraphElement>(null)
  // The form goes away once it's sent; keep the keyboard's place on the message.
  useEffect(() => { if (sent) done.current?.focus() }, [sent])

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (busy) return
    setBusy(true)
    setErr('')
    try {
      await publicApi.requestInvite(email.trim())
      setSent(true)
    } catch (e) {
      setErr((e as Error).message)
      input.current?.focus()
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="pub-invite-form">
      {!sent && (
        <form onSubmit={submit} aria-busy={busy}>
          <div className="pub-field">
            <label htmlFor="invite-email">Email</label>
            <input ref={input} id="invite-email" type="email" autoComplete="email" required maxLength={254} placeholder="you@example.com"
              aria-describedby="invite-note" value={email} onChange={(e) => setEmail(e.target.value)} />
          </div>
          <button className="primary pub-btn" aria-disabled={busy}>{busy ? <><span className="spinner" aria-hidden="true" /> Sending…</> : 'Request an invite'}</button>
          <p id="invite-note" className="pub-note">We use your email only to send you an invite.</p>
          {err && <div className="callout bad" role="alert">{err}</div>}
        </form>
      )}
      <div role="status">
        {sent && <p ref={done} tabIndex={-1} className="callout good"><strong>Thanks, you're on the list.</strong> We'll write to you when there's a place.</p>}
      </div>
    </div>
  )
}
