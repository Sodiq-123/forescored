import { useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { auth } from '../api'
import { PasswordInput } from '../components'
import { useAuth } from '../session'

/** Take everything away, or delete it. */
export function Data() {
  const { setMe } = useAuth()
  const nav = useNavigate()
  const [confirming, setConfirming] = useState(false)
  const [pw, setPw] = useState('')
  const [err, setErr] = useState('')
  const del = async (e: FormEvent) => {
    e.preventDefault()
    try {
      await auth.deleteAccount(pw)
      setMe(null)
      nav('/login', { replace: true })
    } catch (e) {
      setErr((e as Error).message)
    }
  }
  return (
    <div className="you-data">
      <div>
        <h3>Take it with you</h3>
        <p className="soft">Everything above, plus your watchlist and journal, as one JSON file.</p>
        <a className="slab-go alone" href="/api/account/export" download>Download my data</a>
      </div>
      <div>
        <h3>Or delete it</h3>
        <p className="soft">Your account, profile, watchlist and journal go. This can’t be undone.</p>
        {!confirming ? <button className="txt you-delete" onClick={() => setConfirming(true)}>Delete my account</button> : (
          <form onSubmit={del}>
            <div className="slabs">
              <label className="slab"><span>Your password, to confirm</span><PasswordInput autoComplete="current-password" required value={pw} onChange={(e) => setPw(e.target.value)} autoFocus /></label>
              <button className="slab-go">Delete everything</button>
            </div>
            {err && <p className="you-said" role="alert"><b>That didn’t work.</b> {err}</p>}
            <button type="button" className="txt you-delete" onClick={() => { setConfirming(false); setPw(''); setErr('') }}>Keep my account</button>
          </form>
        )}
      </div>
    </div>
  )
}
