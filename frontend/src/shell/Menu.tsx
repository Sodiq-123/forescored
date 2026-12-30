import { useState } from 'react'
import { Link, useLocation } from 'react-router-dom'
import type { Status, ThemeChoice } from '../api'
import { ago } from '../format'
import { useAuth, useMe } from '../session'
import { useTheme } from '../useTheme'
import { ADMIN, BAR, isOpen, MENU, type PageLink } from './pages'
import { useDialog } from './useDialog'

const THEMES: [ThemeChoice, string][] = [['auto', 'Same as device'], ['light', 'Light'], ['dark', 'Dark']]

/** Everything that isn't in the bar, the colours, how the server is doing, and the way out. */
export function Menu({ open, onClose, status }: { open: boolean; onClose: () => void; status: Status | null }) {
  const me = useMe()
  const { signOut } = useAuth()
  const { pathname } = useLocation()
  const { theme, choose, err } = useTheme()
  const dialog = useDialog(open, onClose)
  const item = (p: PageLink, narrowOnly = false) => (
    <Link key={p.to} to={p.to} className={narrowOnly ? 'narrow-only' : undefined} aria-current={isOpen(p.to, pathname) ? 'page' : undefined} onClick={onClose}>{p.label}</Link>
  )
  return (
    <dialog className="menu-dialog" aria-label="Menu" {...dialog}>
      {BAR.map((p) => item(p, true))}
      {MENU.map((p) => item(p))}
      {me.user.role === 'admin' && item(ADMIN)}
      <p className="soft sm">Colours</p>
      {THEMES.map(([v, label]) => <button key={v} aria-pressed={theme === v} onClick={() => choose(v)}>{label}</button>)}
      {err && <p className="sm" role="alert">{err}</p>}
      <p className="soft sm">{status ? <Health status={status} /> : 'Can’t reach the server.'}</p>
      <p className="soft sm">Signed in as {me.user.name || me.user.email}</p>
      <button onClick={signOut}>Sign out</button>
    </dialog>
  )
}

const never = (t: string) => !t || t.startsWith('0001')

/** When the forecasts were last updated, when they will be, and whether the AI analyst is on. */
function Health({ status }: { status: Status }) {
  const [today] = useState(() => new Date().toDateString())
  const s = status.scheduler
  const next = new Date(s.nextRun)
  const time = next.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' })
  const day = next.toDateString() === today ? '' : `${next.toLocaleDateString(undefined, { weekday: 'long' })} `
  return (
    <>
      {s.running ? 'Updating the forecasts now.' : never(s.lastRun) ? 'Not updated yet.' : `Updated ${ago(s.lastRun)}.`}
      {!s.running && !never(s.nextRun) && ` Next: ${day}${time}.`}
      {status.scan.running && ' Scanning for opportunities.'}
      <br />AI analyst {status.llm ? 'on' : 'off'}
    </>
  )
}
