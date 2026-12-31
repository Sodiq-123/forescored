import { useState } from 'react'

/** A button that asks once more, in place, and says what went wrong. */
export function Confirm({ label, question, yes, no = 'Keep it', act }: { label: string; question: string; yes: string; no?: string; act: () => Promise<unknown> }) {
  const [state, setState] = useState<'' | 'asking' | 'busy'>('')
  const [err, setErr] = useState('')
  const go = async () => {
    setState('busy')
    setErr('')
    try {
      await act()
    } catch (e) {
      setErr((e as Error).message)
    }
    setState('')
  }
  if (!state) return <span className="journal-confirm"><button className="txt" onClick={() => setState('asking')}>{label}</button>{err && <span role="alert">{err}</span>}</span>
  return (
    <span className="journal-confirm" role="group" aria-label={question}>
      <span>{question}</span>
      <button className="txt" autoFocus disabled={state === 'busy'} onClick={go}>{state === 'busy' ? 'One moment…' : yes}</button>
      <button className="txt" disabled={state === 'busy'} onClick={() => setState('')}>{no}</button>
    </span>
  )
}
