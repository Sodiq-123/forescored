import { useEffect, type ReactNode } from 'react'
import { Link, useLocation } from 'react-router-dom'
import { Brand } from '../components'
import './public.css'

interface Props {
  children: ReactNode
  footer?: ReactNode // links and notes beside the disclaimer
  closing?: ReactNode // a last coloured section that the footer belongs to
  light?: boolean // whatever the visitor's own setting
}

/** Header, footer and scrolling shared by the pages anyone can open. */
export function PublicLayout({ children, footer, closing, light }: Props) {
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
    <div className="public" data-theme={light ? 'light' : undefined}>
      <a className="skip" href="#main">Skip to the content</a>
      <header className="sky">
        <div className="wrap public-bar">
          <Brand />
          <Link className="txt" to="/login">Sign in</Link>
          {pathname !== '/' && <Link className="btn primary" to="/#invite">Ask for an invite</Link>}
        </div>
      </header>
      <main id="main" tabIndex={-1}>{children}</main>
      <div className={closing ? 'sky public-closing' : undefined}>
        {closing}
        <footer className="wrap foot">
          <span>Forescored shows probabilities, not promises. Nothing here is financial advice.</span>
          {footer}
        </footer>
      </div>
    </div>
  )
}
