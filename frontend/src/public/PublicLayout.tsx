import { useEffect, type ReactNode } from 'react'
import { Link, NavLink, useLocation } from 'react-router-dom'
import { Brand } from '../components'
import './public.css'

/** Header, footer and scrolling shared by the pages anyone can open. */
export function PublicLayout({ children }: { children: ReactNode }) {
  const { pathname, hash, key } = useLocation()
  // The router doesn't scroll by itself: go to the part the link names, or the top.
  useEffect(() => {
    const target = hash ? document.getElementById(hash.slice(1)) : null
    if (!target) {
      window.scrollTo(0, 0)
      return
    }
    target.scrollIntoView()
    target.focus({ preventScroll: true }) // so the keyboard carries on from there
  }, [pathname, hash, key])

  return (
    <div className="pub">
      <a className="pub-skip" href="#main">Skip to the content</a>
      <header className="pub-header">
        <nav aria-label="Main" className="pub-nav">
          <Brand />
          <div className="pub-links">
            <NavLink to="/track-record">Track record</NavLink>
            <Link to="/#how">How it works</Link>
          </div>
          <Link to="/login" className="pub-signin">Sign in</Link>
          <Link to="/#invite" className="btn primary pub-btn small">Request an invite</Link>
        </nav>
      </header>
      <main id="main" tabIndex={-1}>{children}</main>
      <footer className="pub-footer">
        <p>Forescored shows probabilities, not promises. Nothing here is financial advice; past accuracy doesn't predict future accuracy.</p>
      </footer>
    </div>
  )
}
