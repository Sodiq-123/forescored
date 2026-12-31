import { useState, type FormEvent } from 'react'
import { auth, type Invite } from '../api'
import { shortDate } from '../format'
import { SecretLink } from './SecretLink'

interface Props { list: Invite[] | null; reload: () => Promise<void>; onError: (e: string) => void }
const FACES = 40 // more places than this are drawn as a bar

/** Links that let a number of people in, for a number of days. */
export function Invites({ list, reload, onError }: Props) {
  const [note, setNote] = useState('')
  const [uses, setUses] = useState(20)
  const [days, setDays] = useState(14)
  const [role, setRole] = useState('member')
  const [now] = useState(() => Date.now())
  const [made, setMade] = useState<{ link: string } | null>(null)
  const create = async (e: FormEvent) => {
    e.preventDefault()
    onError('')
    try {
      setMade(await auth.createInvite({ note, maxUses: uses, days, role }))
      setNote('')
      reload()
    } catch (e) {
      onError((e as Error).message)
    }
  }
  const isDead = (i: Invite) => i.revoked || i.uses >= i.maxUses || Date.parse(i.expiresAt) < now
  const sorted = [...(list ?? [])].sort((a, b) => Number(isDead(a)) - Number(isDead(b)))
  return (
    <section>
      <h2 className="section-title">Let people in</h2>
      <p className="soft">One link can be shared with a whole group. You decide how many may use it, and for how long.</p>
      <form className="slabs admin-make" onSubmit={create}>
        <label className="slab who"><span>A link for</span><input value={note} maxLength={200} onChange={(e) => setNote(e.target.value)} placeholder="Friends, say. Only you see this" /></label>
        <label className="slab"><span>How many people</span><input type="number" min={1} max={1000} required value={uses} onChange={(e) => setUses(Number(e.target.value))} /></label>
        <label className="slab"><span>For how many days</span><input type="number" min={1} max={90} required value={days} onChange={(e) => setDays(Number(e.target.value))} /></label>
        <label className="slab"><span>They join as</span><select value={role} onChange={(e) => setRole(e.target.value)}><option value="member">Members</option><option value="admin">Admins</option></select></label>
        <button className="slab-go">Make the link</button>
      </form>
      {role === 'admin' && <p className="admin-warning" role="status"><b>Admins can run scans, retrain models, change anyone’s role and switch accounts off.</b> Keep admin invites to people you trust.</p>}
      <div role="status">{made && <SecretLink key={made.link} link={made.link}>Copy this link now. It isn’t shown again: we only store a fingerprint of it.</SecretLink>}</div>
      {sorted.length > 0 && (
        <ul className="admin-rows">
          {sorted.map((i) => {
            const dead = isDead(i), state = i.revoked ? 'Revoked' : i.uses >= i.maxUses ? 'Full' : Date.parse(i.expiresAt) < now ? `Ran out ${shortDate(i.expiresAt)}` : `Open until ${shortDate(i.expiresAt)}`
            return (
              <li key={i.id} className={dead ? 'done' : undefined}>
                <div>
                  <b className="admin-big">{i.note || 'No note'}</b>
                  <span className="soft">{state}. {i.role === 'admin' ? 'Joins as an admin. ' : ''}Made by {i.createdBy || 'someone who has left'}</span>
                </div>
                <div className="admin-used">
                  <span className={i.maxUses > FACES ? 'admin-places bar' : 'admin-places'} aria-hidden="true">
                    {i.maxUses > FACES ? <i style={{ width: `${(100 * i.uses) / i.maxUses}%` }} /> : Array.from({ length: i.maxUses }, (_, n) => <i key={n} className={n < i.uses ? 'in' : undefined} />)}
                  </span>
                  <span>{i.uses} of {i.maxUses} used</span>
                </div>
                <div className="admin-do">{!dead && <button className="txt quiet" onClick={() => auth.revokeInvite(i.id).then(reload).catch((e) => onError((e as Error).message))} aria-label={`Revoke the link for ${i.note || 'no note'}`}>Revoke</button>}</div>
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}
