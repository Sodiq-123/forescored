import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { Link, useLocation } from 'react-router-dom'
import type { Status } from '../api'
import { Brand } from '../components'
import { useOpenOnPage } from '../hooks'
import { useMe } from '../session'
import { Find } from './Find'
import { Menu } from './Menu'
import { BAR, isOpen } from './pages'
import './shell.css'

/** Pages that start on the coloured field, and draw their own width. */
const onSky = (path: string) => path === '/' || path === '/track-record' || path.startsWith('/asset/')

/** The bar, the phone's tabs, Find and the menu round every signed-in page. */
export function Shell({ status, unreachable, children }: { status: Status | null; unreachable: boolean; children: ReactNode }) {
  const me = useMe()
  const { pathname } = useLocation()
  const [menu, setMenu] = useOpenOnPage()
  const [find, setFind] = useState(false)
  const closeMenu = useCallback(() => setMenu(false), [setMenu])
  const closeFind = useCallback(() => setFind(false), [])
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (e.key !== '/' || e.metaKey || e.ctrlKey || e.altKey || (e.target as Element).closest?.('input, textarea, select, dialog, [contenteditable]')) return
      e.preventDefault()
      setFind(true)
    }
    document.addEventListener('keydown', key)
    return () => document.removeEventListener('keydown', key)
  }, [])

  const sky = onSky(pathname)
  const link = (to: string, label: string, className?: string) => (
    <Link key={to} to={to} className={className} data-label={label} aria-current={isOpen(to, pathname) ? 'page' : undefined}>{label}</Link>
  )
  const more = !['/', '/track-record'].some((to) => isOpen(to, pathname)) // on a phone the rest is under More
  return (
    <div className="shell">
      <a className="skip" href="#main">Skip to the content</a>
      <header className={sky ? 'sky' : undefined}>
        <div className="wrap topbar">
          <Brand />
          <nav aria-label="Main">
            {BAR.map((p) => link(p.to, p.label, p.needs && `needs-${p.needs}`))}
            <button className="more" onClick={() => setMenu(true)} aria-haspopup="dialog">More</button>
          </nav>
          <div className="topbar-end">
            {status?.scheduler.running && <span className="soft sm updating" role="status">Updating the forecasts…</span>}
            <button className="topbar-find" onClick={() => setFind(true)} aria-haspopup="dialog" aria-keyshortcuts="/">Find<kbd>/</kbd></button>
            <button onClick={() => setMenu(true)} aria-haspopup="dialog" aria-label={`Menu, signed in as ${me.user.name || me.user.email}`}><span className="who">{me.user.name || 'You'}</span></button>
          </div>
        </div>
        {unreachable && <p className="wrap sm unreachable" role="status">We can’t reach the server. What you see may be out of date; we’ll keep trying.</p>}
      </header>
      <main id="main" tabIndex={-1} className={sky ? undefined : 'wrap page'}>{children}</main>
      <footer className={pathname.startsWith('/asset/') ? 'sky' : undefined}>
        <div className="wrap foot"><span>Forescored shows probabilities, not promises. Nothing here is financial advice.</span></div>
      </footer>
      <nav className="tabs-phone" aria-label="Main, on a phone">
        {link('/', 'Today')}
        <button onClick={() => setFind(true)} aria-haspopup="dialog">Find</button>
        {link('/track-record', 'Record')}
        <button onClick={() => setMenu(true)} aria-haspopup="dialog" className={more ? 'on' : undefined}>More</button>
      </nav>
      <Find open={find} onClose={closeFind} />
      <Menu open={menu} onClose={closeMenu} status={status} />
    </div>
  )
}
