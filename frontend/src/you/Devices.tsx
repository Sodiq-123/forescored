import { useCallback, useEffect, useState } from 'react'
import { auth, type SessionInfo } from '../api'
import { Loading } from '../components'
import { ago } from '../format'

function device(ua: string) {
  const os = /iPhone|iPad/.test(ua) ? 'iPhone/iPad' : /Android/.test(ua) ? 'Android' : /Mac OS X/.test(ua) ? 'Mac' : /Windows/.test(ua) ? 'Windows' : /Linux/.test(ua) ? 'Linux' : ''
  const br = /Edg\//.test(ua) ? 'Edge' : /Chrome\//.test(ua) ? 'Chrome' : /Firefox\//.test(ua) ? 'Firefox' : /Safari\//.test(ua) ? 'Safari' : ''
  return [br, os].filter(Boolean).join(' on ') || ua.slice(0, 60) || 'Unknown device'
}

/** Where the account is signed in. */
export function Devices() {
  const [list, setList] = useState<SessionInfo[] | null>(null)
  const [err, setErr] = useState('')
  const load = useCallback(() => auth.sessions().then(setList).catch((e) => setErr((e as Error).message)), [])
  useEffect(() => {
    load()
  }, [load])
  const revoke = (id: number) => { setErr(''); auth.revokeSession(id).then(load).catch((e) => setErr((e as Error).message)) }
  return (
    <>
      {err && <p role="alert"><b>That didn’t work.</b> {err}</p>}
      {!list ? !err && <Loading label="Loading…" /> : (
        <ul className="plain-list you-devices">
          {list.map((s) => (
            <li key={s.id}>
              <h3>{device(s.userAgent)}</h3>
              <p className="soft">{s.ip || 'Address unknown'}<br />Signed in {new Date(s.createdAt).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' })}, active {ago(s.lastSeenAt)}</p>
              {s.current ? <b>This device</b> : <button className="txt" onClick={() => revoke(s.id)} aria-label={`Sign out ${device(s.userAgent)}`}>Sign out</button>}
            </li>
          ))}
        </ul>
      )}
      {(list ?? []).some((s) => !s.current) && <button className="txt you-all" onClick={() => revoke(0)}>Sign out all other devices</button>}
    </>
  )
}
