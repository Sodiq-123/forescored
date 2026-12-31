import { useState } from 'react'
import { auth, type InviteRequest } from '../api'
import { ago } from '../format'
import { Address } from './Address'
import { SecretLink } from './SecretLink'

interface Props { list: InviteRequest[] | null; reload: () => Promise<void>; onError: (e: string) => void }

/** People who left their email on the front page. */
export function Waiting({ list, reload, onError }: Props) {
  const [busy, setBusy] = useState(0) // the request being invited
  const [made, setMade] = useState<{ email: string; link: string; emailed: boolean } | null>(null)
  const invite = async (r: InviteRequest) => {
    onError('')
    setBusy(r.id)
    try {
      setMade({ email: r.email, ...(await auth.sendInvite(r.id)) })
      await reload()
    } catch (e) {
      onError((e as Error).message)
    } finally {
      setBusy(0)
    }
  }
  const remove = (r: InviteRequest) => {
    if (!confirm(`Remove ${r.email} from this list? Their email is deleted.`)) return
    auth.deleteInviteRequest(r.id).then(() => onError('')).then(reload).catch((e) => onError((e as Error).message))
  }
  return (
    <section>
      <h2 className="section-title">Asking to come in</h2>
      <p className="soft">They left their email on the front page. Inviting someone makes a link just for them.</p>
      <div role="status">
        {made && <SecretLink key={made.link} link={made.link}>{made.emailed ? `Invite emailed to ${made.email}. Here is the same link in case it doesn’t arrive.` : `Invite link made for ${made.email}. It was not emailed, so copy it and send it to them.`}</SecretLink>}
      </div>
      {list && (list.length === 0 ? <p className="admin-none">Nobody is waiting for an invite.</p> : (
        <ul className="admin-rows">
          {[...list].sort((a, b) => Number(!!a.invitedAt) - Number(!!b.invitedAt)).map((r) => (
            <li key={r.id} className={r.invitedAt ? 'done' : undefined}>
              <div><b className="admin-big" id={`asked-${r.id}`}><Address email={r.email} /></b><span className="soft">Asked {ago(r.createdAt)}{r.invitedAt && `, invited ${ago(r.invitedAt)}`}</span></div>
              <div className="admin-do">
                <button className="txt" disabled={busy !== 0} onClick={() => invite(r)} aria-describedby={`asked-${r.id}`}>{busy === r.id ? 'Inviting…' : r.invitedAt ? 'Invite again' : 'Invite'}</button>
                <button className="txt quiet" onClick={() => remove(r)} aria-describedby={`asked-${r.id}`}>Remove</button>
              </div>
            </li>
          ))}
        </ul>
      ))}
    </section>
  )
}
