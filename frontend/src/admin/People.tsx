import { useState } from 'react'
import { auth, type UserRow } from '../api'
import { ago, shortDate } from '../format'
import { useMe } from '../session'
import { Address } from './Address'
import { SecretLink } from './SecretLink'

interface Props { list: UserRow[] | null; reload: () => Promise<void>; onError: (e: string) => void }
const SETUP: Record<string, string> = { done: 'answered the questions', skipped: 'skipped the questions' }

/** Everyone with an account, by name. */
export function People({ list, reload, onError }: Props) {
  const me = useMe()
  const [link, setLink] = useState<{ email: string; link: string } | null>(null)
  const act = (p: Promise<unknown>) => p.then(() => onError('')).then(reload).catch((e) => onError((e as Error).message))
  const reset = (u: UserRow) => auth.resetLink(u.id).then((r) => { onError(''); setLink({ email: u.email, link: r.link }) }).catch((e) => onError((e as Error).message))
  return (
    <section>
      <h2 className="section-title">Everyone inside</h2>
      <div role="status">{link && <SecretLink key={link.link} link={link.link}>Reset link for {link.email}. It works once, for 24 hours. Send it to them privately.</SecretLink>}</div>
      <ul className="admin-rows people">
        {(list ?? []).map((u) => {
          const mine = u.id === me.user.id, who = u.name || u.email
          return (
            <li key={u.id} className={u.disabled ? 'done' : undefined}>
              <div>
                <b className="admin-big">{u.name || <Address email={u.email} />}</b>
                <span className="soft">{[mine && 'You', u.role === 'admin' ? 'Admin' : 'Member', u.disabled && 'switched off', u.name && u.email].filter(Boolean).join(', ')}</span>
              </div>
              <p className="soft">
                Watching {u.watching}, {u.positions} in the journal. Joined {shortDate(u.createdAt)}, {u.lastLoginAt ? `last signed in ${ago(u.lastLoginAt)}` : 'never signed in'}. {(SETUP[u.profileStatus] ?? 'hasn’t seen the questions yet').replace(/^./, (c) => c.toUpperCase())}.
              </p>
              {!mine && (
                <div className="admin-do" role="group" aria-label={who}>
                  <button className="txt" onClick={() => act(auth.updateUser(u.id, { role: u.role === 'admin' ? 'member' : 'admin' }))}>{u.role === 'admin' ? 'Make member' : 'Make admin'}</button>
                  <button className="txt" onClick={() => reset(u)}>Reset link</button>
                  <button className="txt" onClick={() => act(auth.updateUser(u.id, { disabled: !u.disabled }))}>{u.disabled ? 'Switch on' : 'Switch off'}</button>
                  <button className="txt quiet" onClick={() => confirm(`Delete ${u.email} and their watchlist and journal? This can't be undone.`) && act(auth.deleteUser(u.id))}>Delete</button>
                </div>
              )}
            </li>
          )
        })}
      </ul>
    </section>
  )
}
