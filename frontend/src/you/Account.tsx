import { useState, type FormEvent } from 'react'
import { auth } from '../api'
import { PasswordInput } from '../components'
import { useAuth, useMe } from '../session'

interface Said { ok: boolean; text: string }
const Message = ({ said }: { said: Said | null }) => <p className="you-said" role={said && !said.ok ? 'alert' : 'status'}>{said && !said.ok && <b>That didn’t work. </b>}{said?.text}</p>

/** Name, email and password. */
export function Account() {
  return <div className="you-forms"><Details /><Password /></div>
}

function Details() {
  const me = useMe()
  const { setMe } = useAuth()
  const [name, setName] = useState(me.user.name)
  const [email, setEmail] = useState(me.user.email)
  const [pw, setPw] = useState('')
  const [said, setSaid] = useState<Said | null>(null)
  const emailChanged = email.trim().toLowerCase() !== me.user.email
  const save = async (e: FormEvent) => {
    e.preventDefault()
    try {
      setMe(await auth.updateAccount(name, email, pw))
      setPw('')
      setSaid({ ok: true, text: 'Saved.' })
    } catch (e) {
      setSaid({ ok: false, text: (e as Error).message })
    }
  }
  return (
    <form onSubmit={save}>
      <h3>Who you are</h3>
      <div className="slabs">
        <label className="slab"><span>Name</span><input value={name} maxLength={80} autoComplete="name" onChange={(e) => setName(e.target.value)} /></label>
        <label className="slab"><span>Email</span><input type="email" required autoComplete="email" value={email} onChange={(e) => setEmail(e.target.value)} /></label>
        {emailChanged && <label className="slab"><span>Password, to change your email</span><PasswordInput autoComplete="current-password" required value={pw} onChange={(e) => setPw(e.target.value)} /></label>}
        <button className="slab-go">Save</button>
      </div>
      <Message said={said} />
    </form>
  )
}

function Password() {
  const [cur, setCur] = useState('')
  const [next, setNext] = useState('')
  const [said, setSaid] = useState<Said | null>(null)
  const save = async (e: FormEvent) => {
    e.preventDefault()
    try {
      await auth.changePassword(cur, next)
      setCur('')
      setNext('')
      setSaid({ ok: true, text: 'Password changed. Other devices have been signed out.' })
    } catch (e) {
      setSaid({ ok: false, text: (e as Error).message })
    }
  }
  return (
    <form onSubmit={save}>
      <h3>Your password</h3>
      <div className="slabs">
        <label className="slab"><span>Current password</span><PasswordInput autoComplete="current-password" required value={cur} onChange={(e) => setCur(e.target.value)} /></label>
        <label className="slab"><span>New password, at least 10 characters</span><PasswordInput autoComplete="new-password" required minLength={10} value={next} onChange={(e) => setNext(e.target.value)} /></label>
        <button className="slab-go">Change password</button>
      </div>
      <Message said={said} />
    </form>
  )
}
