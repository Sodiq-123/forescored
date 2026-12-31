import { useCallback, useEffect, useState } from 'react'
import { auth, type Invite, type InviteRequest, type UserRow } from '../api'
import { Invites } from '../admin/Invites'
import { People } from '../admin/People'
import { Waiting } from '../admin/Waiting'
import { Loading } from '../components'
import '../admin/admin.css'

/** The guest list: who is in, who is waiting, and the links that let people in. */
export default function Admin() {
  const [requests, setRequests] = useState<InviteRequest[] | null>(null)
  const [invites, setInvites] = useState<Invite[] | null>(null)
  const [users, setUsers] = useState<UserRow[] | null>(null)
  const [err, setErr] = useState('')
  const failed = useCallback((e: unknown) => setErr((e as Error).message), [])
  const loadRequests = useCallback(() => auth.inviteRequests().then((l) => setRequests(l ?? [])).catch(failed), [failed])
  const loadInvites = useCallback(() => auth.invites().then((l) => setInvites(l ?? [])).catch(failed), [failed])
  const loadUsers = useCallback(() => auth.users().then(setUsers).catch(failed), [failed])
  useEffect(() => { loadRequests(); loadInvites(); loadUsers() }, [loadRequests, loadInvites, loadUsers])

  const inside = users?.filter((u) => !u.disabled).length, waiting = requests?.filter((r) => !r.invitedAt).length
  return (
    <>
      <div className="sky">
        <div className="wrap admin-top">
          <h1 className="vh">Admin</h1>
          {inside == null || waiting == null ? !err && <Loading label="Getting the guest list…" /> : (
            <div className="admin-counts">
              <p><b>{inside}</b> <span>{inside === 1 ? 'person is in' : 'people are in'}</span></p>
              <p><b>{waiting}</b> <span>{waiting === 1 ? 'is waiting' : 'are waiting'}</span></p>
            </div>
          )}
          <p className="soft admin-private">You can’t see anyone’s watchlist or journal here, only how many items they have.</p>
        </div>
      </div>
      <div className="wrap admin">
        {err && <p className="admin-problem" role="alert">That didn’t work. {err}</p>}
        <Waiting list={requests} reload={loadRequests} onError={setErr} />
        <Invites list={invites} reload={loadInvites} onError={setErr} />
        <People list={users} reload={loadUsers} onError={setErr} />
      </div>
    </>
  )
}
